package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformNativeRuntimeProofTest {
    @Test
    fun `replacement Start retains an exact stopped predecessor without treating it as a native owner`() {
        val initial = cases().single { it.kind == AndroidHostCommandEffectKind.StartNativeTunnel }
        val predecessor = cursor("a", generation = 7, revision = 3, updated = NOW - 50)
        val desired = cursor("b", generation = 8, revision = 1, updated = NOW - 40)
        val desiredOwner = AndroidTunnelArtifactOwner(desired, DESIRED_ARTIFACT)
        val replacement = initial.copy(
            claim = initial.claim.copy(
                targetSession = predecessor,
                desiredSession = desired,
            ),
            successOwner = desiredOwner,
        )

        val result = observe(
            case = replacement,
            receipt = receipt(
                replacement,
                AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
                desiredOwner,
                witness = "receipt:replacement-start",
            ),
            live = live(desiredOwner, witness = "live:replacement-start"),
        )

        assertEquals(desiredOwner, (result as AndroidPlatformNativeRuntimeProofObservation.Applied).observedOwner)
    }

    @Test
    fun `replacement Start rejects a non-successor predecessor cursor`() {
        val initial = cases().single { it.kind == AndroidHostCommandEffectKind.StartNativeTunnel }
        val predecessor = cursor("a", generation = 7, revision = 3, updated = NOW - 50)
        val desired = cursor("b", generation = 9, revision = 1, updated = NOW - 40)
        val desiredOwner = AndroidTunnelArtifactOwner(desired, DESIRED_ARTIFACT)
        val malformed = initial.copy(
            claim = initial.claim.copy(targetSession = predecessor, desiredSession = desired),
            successOwner = desiredOwner,
        )

        val result = observe(
            case = malformed,
            receipt = receipt(
                malformed,
                AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
                desiredOwner,
                witness = "receipt:malformed-replacement-start",
            ),
            live = live(desiredOwner, witness = "live:malformed-replacement-start"),
        )

        assertTrue(result is AndroidPlatformNativeRuntimeProofObservation.Unknown)
    }

    @Test
    fun `five native kinds map exact succeeded receipts and live owners`() {
        cases().forEachIndexed { index, case ->
            val result = observe(
                case = case,
                receipt = receipt(
                    case,
                    AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
                    case.successOwner,
                    witness = "receipt:success-$index",
                ),
                live = live(case.successOwner, witness = "live:success-$index"),
            )

            val applied = result as AndroidPlatformNativeRuntimeProofObservation.Applied
            assertEquals(case.successOwner, applied.observedOwner)
            assertEquals(case.releasedOwner, applied.releasedOwner)
            assertEquals("receipt:success-$index", applied.externalWitnessID)
        }
    }

    @Test
    fun `five native kinds map exact failed receipts and retained owners`() {
        cases().forEachIndexed { index, case ->
            val result = observe(
                case = case,
                receipt = receipt(
                    case,
                    AndroidPlatformNativeRuntimeReceiptPhase.Failed,
                    case.failureOwner,
                    detail = "terminal native failure $index",
                    witness = "receipt:failure-$index",
                ),
                live = live(case.failureOwner, witness = "live:failure-$index"),
            )

            val failed = result as AndroidPlatformNativeRuntimeProofObservation.Failed
            assertEquals(case.failureOwner, failed.observedOwner)
            assertEquals(case.failureObservation, failed.nativeOwnerObservation)
            assertEquals("terminal native failure $index", failed.detail)
        }
    }

    @Test
    fun `five native kinds map exact not-observed receipts only on intact baselines`() {
        cases().forEachIndexed { index, case ->
            val result = observe(
                case = case,
                receipt = receipt(
                    case,
                    AndroidPlatformNativeRuntimeReceiptPhase.NotObserved,
                    case.beforeOwner,
                    witness = "receipt:not-observed-$index",
                ),
                live = live(case.beforeOwner, witness = "live:not-observed-$index"),
            )

            val notObserved = result as AndroidPlatformNativeRuntimeProofObservation.NotObserved
            assertEquals(case.beforeOwner, notObserved.observedOwner)
        }
    }

    @Test
    fun `runtime loss is explicit for apply kinds and converges cleanup kinds as applied`() {
        cases().forEachIndexed { index, case ->
            val result = observe(
                case = case,
                receipt = receipt(
                    case,
                    AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost,
                    owner = null,
                    detail = "runtime process disappeared $index",
                    witness = "receipt:runtime-lost-$index",
                ),
                live = noService(witness = "live:no-service-$index"),
            )

            if (case.kind in APPLY_KINDS) {
                val lost = result as AndroidPlatformNativeRuntimeProofObservation.RuntimeLost
                assertEquals(case.beforeOwner, lost.expectedOwnerBefore)
                assertEquals(case.successOwner, lost.desiredOwner)
            } else {
                val applied = result as AndroidPlatformNativeRuntimeProofObservation.Applied
                assertEquals(case.releasedOwner, applied.releasedOwner)
                assertEquals(null, applied.observedOwner)
            }
        }
    }

    @Test
    fun `historical apply success without a live runtime becomes runtime-lost`() {
        cases().filter { it.kind in APPLY_KINDS }.forEachIndexed { index, case ->
            val result = observe(
                case = case,
                receipt = receipt(
                    case,
                    AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
                    case.successOwner,
                    witness = "receipt:historical-success-$index",
                ),
                live = noService(witness = "live:lost-success-$index"),
            )

            assertTrue(result is AndroidPlatformNativeRuntimeProofObservation.RuntimeLost)
        }
    }

    @Test
    fun `not-observed baseline loss distinguishes cold apply recovery from completed cleanup`() {
        cases().forEachIndexed { index, case ->
            val result = observe(
                case = case,
                receipt = receipt(
                    case,
                    AndroidPlatformNativeRuntimeReceiptPhase.NotObserved,
                    owner = case.beforeOwner,
                    witness = "receipt:baseline-lost-$index",
                ),
                live = noService(witness = "live:baseline-lost-$index"),
            )

            when (case.kind) {
                AndroidHostCommandEffectKind.StartNativeTunnel ->
                    assertTrue(result is AndroidPlatformNativeRuntimeProofObservation.NotObserved)

                AndroidHostCommandEffectKind.ReloadNativeTunnel,
                AndroidHostCommandEffectKind.RollbackNativeTunnel,
                -> assertTrue(result is AndroidPlatformNativeRuntimeProofObservation.RuntimeLost)

                AndroidHostCommandEffectKind.StopNativeTunnel,
                AndroidHostCommandEffectKind.CleanupSupersededTunnel,
                -> assertTrue(result is AndroidPlatformNativeRuntimeProofObservation.Applied)

                else -> error("non-native test case")
            }
        }
    }

    @Test
    fun `old claim epoch with a stable empty current process is runtime loss not missing proof`() {
        cases().forEachIndexed { index, case ->
            val result = observe(
                case = case,
                receipt = receipt(
                    case,
                    AndroidPlatformNativeRuntimeReceiptPhase.Dispatching,
                    owner = null,
                    witness = "receipt:old-process-$index",
                ),
                live = noService(
                    witness = "live:new-process-$index",
                    currentEpoch = OTHER_EPOCH,
                ),
            )

            if (case.kind in APPLY_KINDS) {
                assertTrue(result is AndroidPlatformNativeRuntimeProofObservation.RuntimeLost)
            } else {
                assertTrue(result is AndroidPlatformNativeRuntimeProofObservation.Applied)
            }
        }
    }

    @Test
    fun `durably sealed claims map from live resources without inventing a Service owner`() {
        cases().forEachIndexed { index, case ->
            val sameEpoch = observe(
                case = case,
                receipt = sealedReceipt(case, "receipt:sealed-$index"),
                live = live(case.beforeOwner, witness = "live:sealed-$index"),
            )
            assertTrue(
                sameEpoch is AndroidPlatformNativeRuntimeProofObservation.NotObserved,
            )

            val crossedProcess = observe(
                case = case,
                receipt = sealedReceipt(case, "receipt:sealed-old-$index"),
                live = noService(
                    witness = "live:sealed-new-$index",
                    currentEpoch = OTHER_EPOCH,
                ),
            )
            if (case.kind in APPLY_KINDS) {
                assertTrue(
                    crossedProcess is AndroidPlatformNativeRuntimeProofObservation.RuntimeLost,
                )
            } else {
                assertTrue(
                    crossedProcess is AndroidPlatformNativeRuntimeProofObservation.Applied,
                )
            }
        }
    }

    @Test
    fun `recovery receipt marker survives Host Unknown overwrite and preserves owner-absent failure`() {
        cases().filter {
            it.kind == AndroidHostCommandEffectKind.ReloadNativeTunnel ||
                it.kind == AndroidHostCommandEffectKind.RollbackNativeTunnel
        }.forEachIndexed { index, case ->
            val recoveryReceipt = receipt(
                case = case,
                phase = AndroidPlatformNativeRuntimeReceiptPhase.Failed,
                owner = null,
                detail = "cold recovery validation failed",
                witness = "receipt:recovery-failed-$index",
            ).copy(
                recoveryAuthorizationFingerprint = "sha256:${"7".repeat(64)}",
            )
            val result = AndroidPlatformNativeRuntimeProofPolicy.observe(
                claim = case.claim,
                rollbackPredecessorArtifact = case.rollbackPredecessorArtifact,
                receipt = recoveryReceipt,
                live = live(null, witness = "live:recovery-empty-$index"),
                runtimeRecoveryAuthorized = true,
            )

            val failed = result as AndroidPlatformNativeRuntimeProofObservation.Failed
            assertNull(failed.observedOwner)
            assertEquals(
                AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent,
                failed.nativeOwnerObservation,
            )
        }
    }

    @Test
    fun `registered dispatching and unknown receipts never infer an outcome from live state`() {
        cases().forEachIndexed { index, case ->
            listOf(
                AndroidPlatformNativeRuntimeReceiptPhase.Registered,
                AndroidPlatformNativeRuntimeReceiptPhase.Dispatching,
                AndroidPlatformNativeRuntimeReceiptPhase.Unknown,
            ).forEach { phase ->
                val result = observe(
                    case = case,
                    receipt = receipt(
                        case,
                        phase,
                        owner = null,
                        detail = "outcome unavailable".takeIf {
                            phase == AndroidPlatformNativeRuntimeReceiptPhase.Unknown
                        },
                        witness = "receipt:pending-$index-${phase.wireValue}",
                    ),
                    live = live(
                        case.successOwner,
                        witness = "live:pending-$index-${phase.wireValue}",
                    ),
                )

                assertTrue(result is AndroidPlatformNativeRuntimeProofObservation.Unknown)
            }
        }
    }

    @Test
    fun `cleanup may prove one superseded owner absent while another exact owner remains`() {
        val cleanup = cases().single {
            it.kind == AndroidHostCommandEffectKind.CleanupSupersededTunnel
        }
        val otherOwner = AndroidTunnelArtifactOwner(OTHER_CURSOR, OTHER_ARTIFACT)

        val result = observe(
            case = cleanup,
            receipt = receipt(
                cleanup,
                AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
                owner = null,
                witness = "receipt:cleanup-superseded",
            ),
            live = live(otherOwner, witness = "live:other-owner"),
        )

        val applied = result as AndroidPlatformNativeRuntimeProofObservation.Applied
        assertEquals(otherOwner, applied.observedOwner)
        assertEquals(cleanup.releasedOwner, applied.releasedOwner)
    }

    @Test
    fun `wrong claim fingerprint epoch generation and terminal owner fail closed`() {
        val reload = cases().single {
            it.kind == AndroidHostCommandEffectKind.ReloadNativeTunnel
        }
        val exact = receipt(
            reload,
            AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
            reload.successOwner,
            witness = "receipt:exact",
        )
        val wrongFingerprint = exact.copy(
            key = exact.key.copy(claimFingerprint = "sha256:${"f".repeat(64)}"),
        )
        val wrongEpoch = exact.copy(
            key = exact.key.copy(processEpoch = OTHER_EPOCH),
        )
        val wrongGeneration = exact.copy(
            key = exact.key.copy(serviceGeneration = SERVICE_GENERATION + 1),
        )
        val wrongOwner = exact.copy(outcomeOwner = OTHER_OWNER)

        listOf(wrongFingerprint, wrongEpoch, wrongGeneration, wrongOwner).forEach { candidate ->
            val result = observe(
                reload,
                candidate,
                live(reload.successOwner, witness = "live:exact-reload"),
            )
            assertTrue(result is AndroidPlatformNativeRuntimeProofObservation.Unknown)
        }
    }

    @Test
    fun `rollback requires its exact predecessor artifact`() {
        val rollback = cases().single {
            it.kind == AndroidHostCommandEffectKind.RollbackNativeTunnel
        }
        val failed = receipt(
            rollback,
            AndroidPlatformNativeRuntimeReceiptPhase.Failed,
            rollback.failureOwner,
            detail = "rollback failed",
            witness = "receipt:rollback-failed",
        )
        val live = live(rollback.failureOwner, witness = "live:rollback-failed")

        val missing = AndroidPlatformNativeRuntimeProofPolicy.observe(
            claim = rollback.claim,
            rollbackPredecessorArtifact = null,
            receipt = failed,
            live = live,
        )
        val wrong = AndroidPlatformNativeRuntimeProofPolicy.observe(
            claim = rollback.claim,
            rollbackPredecessorArtifact = OTHER_ARTIFACT,
            receipt = failed,
            live = live,
        )

        assertTrue(missing is AndroidPlatformNativeRuntimeProofObservation.Unknown)
        assertTrue(wrong is AndroidPlatformNativeRuntimeProofObservation.Unknown)
    }

    @Test
    fun `partial in-flight poisoned and mixed revision snapshots fail closed`() {
        val start = cases().single {
            it.kind == AndroidHostCommandEffectKind.StartNativeTunnel
        }
        val success = receipt(
            start,
            AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
            start.successOwner,
            witness = "receipt:start-success",
        )
        val exactResources = resources(start.successOwner)
        val snapshots = listOf(
            live(
                start.successOwner,
                witness = "live:partial",
                resources = exactResources.copy(runtimeMonitorActive = false, monitorOwner = null),
            ),
            live(
                start.successOwner,
                witness = "live:in-flight",
                resources = exactResources.copy(operationInFlight = true),
            ),
            live(
                start.successOwner,
                witness = "live:poisoned",
                resources = exactResources.copy(
                    poisoned = true,
                    poisonDetail = "late native completion",
                ),
            ),
            live(
                start.successOwner,
                witness = "live:mixed-revision",
                revisionBefore = RESOURCE_REVISION,
                revisionAfter = RESOURCE_REVISION + 1,
            ),
            live(
                start.successOwner,
                witness = "live:mixed-owner",
                resources = exactResources.copy(networkOwner = OTHER_OWNER),
            ),
        )

        snapshots.forEach { snapshot ->
            val result = observe(start, success, snapshot)
            assertTrue(result is AndroidPlatformNativeRuntimeProofObservation.Unknown)
        }
    }

    @Test
    fun `mixed service identity and live identity from another epoch fail closed`() {
        val start = cases().first()
        val success = receipt(
            start,
            AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
            start.successOwner,
            witness = "receipt:identity",
        )
        val current = identity(EPOCH)
        val other = identity(OTHER_EPOCH)
        val mixedIdentity = live(
            start.successOwner,
            witness = "live:mixed-identity",
            identityBefore = current,
            identityAfter = other,
        )
        val foreignIdentity = live(
            start.successOwner,
            witness = "live:foreign-identity",
            identityBefore = other,
            identityAfter = other,
        )

        listOf(mixedIdentity, foreignIdentity).forEach { snapshot ->
            assertTrue(
                observe(start, success, snapshot) is
                    AndroidPlatformNativeRuntimeProofObservation.Unknown,
            )
        }
    }

    @Test
    fun `receipt and snapshot value objects reject malformed or oversized evidence`() {
        assertThrows(IllegalArgumentException::class.java) {
            AndroidPlatformNativeRuntimeProcessEpoch("process-1")
        }
        assertEquals(EPOCH, AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(EPOCH.leaseOwner()))
        assertThrows(IllegalArgumentException::class.java) {
            AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(
                "android-durable-host:pe1:${"A".repeat(64)}",
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidPlatformNativeRuntimeReceiptKey.forClaim(
                claim = cases().first().claim,
                processEpoch = OTHER_EPOCH,
                serviceGeneration = SERVICE_GENERATION,
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            receipt(
                cases().first(),
                AndroidPlatformNativeRuntimeReceiptPhase.Unknown,
                owner = null,
                detail = "界".repeat(600),
                witness = "receipt:oversized",
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidPlatformNativeRuntimeReceipt(
                key = key(cases().first()),
                phase = AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost,
                resourceRevision = RESOURCE_REVISION,
                recordedUnixMs = NOW,
                externalWitnessID = "receipt:runtime-lost-owner",
                outcomeOwner = DESIRED_OWNER,
                detail = "runtime lost",
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidPlatformNativeRuntimeLiveSnapshot(
                currentProcessEpoch = EPOCH,
                serviceIdentityBefore = null,
                serviceIdentityAfter = null,
                resourceRevisionBefore = 0,
                resourceRevisionAfter = 0,
                resources = resources(DESIRED_OWNER),
                observedUnixMs = NOW + 10,
                externalWitnessID = "live:no-service-with-resources",
            )
        }
    }

    private fun observe(
        case: NativeCase,
        receipt: AndroidPlatformNativeRuntimeReceipt,
        live: AndroidPlatformNativeRuntimeLiveSnapshot,
    ): AndroidPlatformNativeRuntimeProofObservation =
        AndroidPlatformNativeRuntimeProofPolicy.observe(
            claim = case.claim,
            rollbackPredecessorArtifact = case.rollbackPredecessorArtifact,
            receipt = receipt,
            live = live,
        )

    private fun receipt(
        case: NativeCase,
        phase: AndroidPlatformNativeRuntimeReceiptPhase,
        owner: AndroidTunnelArtifactOwner?,
        detail: String? = null,
        witness: String,
    ) = AndroidPlatformNativeRuntimeReceipt(
        key = key(case),
        phase = phase,
        resourceRevision = RECEIPT_RESOURCE_REVISION,
        recordedUnixMs = NOW,
        externalWitnessID = witness,
        outcomeOwner = owner,
        detail = detail,
    )

    private fun key(case: NativeCase) =
        AndroidPlatformNativeRuntimeReceiptKey.forClaim(
            claim = case.claim,
            processEpoch = EPOCH,
            serviceGeneration = SERVICE_GENERATION,
        )

    private fun sealedReceipt(
        case: NativeCase,
        witness: String,
    ) = AndroidPlatformNativeRuntimeReceipt(
        key = key(case).copy(serviceGeneration = 0),
        phase = AndroidPlatformNativeRuntimeReceiptPhase.NotObserved,
        origin = AndroidPlatformNativeRuntimeReceiptOrigin.SealedBeforeDispatch,
        resourceRevision = RECEIPT_RESOURCE_REVISION,
        recordedUnixMs = NOW,
        externalWitnessID = witness,
    )

    private fun live(
        owner: AndroidTunnelArtifactOwner?,
        witness: String,
        resources: AndroidPlatformNativeRuntimeResourceVector = resources(owner),
        identityBefore: AndroidPlatformNativeRuntimeServiceIdentity = identity(EPOCH),
        identityAfter: AndroidPlatformNativeRuntimeServiceIdentity = identity(EPOCH),
        revisionBefore: Long = RESOURCE_REVISION,
        revisionAfter: Long = RESOURCE_REVISION,
    ) = AndroidPlatformNativeRuntimeLiveSnapshot(
        currentProcessEpoch = EPOCH,
        serviceIdentityBefore = identityBefore,
        serviceIdentityAfter = identityAfter,
        resourceRevisionBefore = revisionBefore,
        resourceRevisionAfter = revisionAfter,
        resources = resources,
        observedUnixMs = NOW + 10,
        externalWitnessID = witness,
    )

    private fun noService(
        witness: String,
        currentEpoch: AndroidPlatformNativeRuntimeProcessEpoch = EPOCH,
    ) = AndroidPlatformNativeRuntimeLiveSnapshot(
        currentProcessEpoch = currentEpoch,
        serviceIdentityBefore = null,
        serviceIdentityAfter = null,
        resourceRevisionBefore = 0,
        resourceRevisionAfter = 0,
        resources = AndroidPlatformNativeRuntimeResourceVector.noService(),
        observedUnixMs = NOW + 10,
        externalWitnessID = witness,
    )

    private fun resources(owner: AndroidTunnelArtifactOwner?) =
        if (owner == null) {
            AndroidPlatformNativeRuntimeResourceVector(
                lifecycleActive = true,
                foregroundReady = true,
                commandServerActive = false,
                commandOwner = null,
                runtimeMonitorActive = false,
                monitorOwner = null,
                tunOpen = false,
                tunOwner = null,
                networkMonitorRunning = false,
                networkRegistrationConfirmed = false,
                networkOwner = null,
                operationInFlight = false,
                poisoned = false,
            )
        } else {
            AndroidPlatformNativeRuntimeResourceVector(
                lifecycleActive = true,
                foregroundReady = true,
                commandServerActive = true,
                commandOwner = owner,
                runtimeMonitorActive = true,
                monitorOwner = owner,
                tunOpen = true,
                tunOwner = owner,
                networkMonitorRunning = true,
                networkRegistrationConfirmed = true,
                networkOwner = owner,
                operationInFlight = false,
                poisoned = false,
            )
        }

    private fun identity(epoch: AndroidPlatformNativeRuntimeProcessEpoch) =
        AndroidPlatformNativeRuntimeServiceIdentity(epoch, SERVICE_GENERATION)

    private fun cases(): List<NativeCase> {
        val start = claim(
            index = 1,
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            operation = AndroidHostCommandOperation.StartTunnel,
            target = null,
            desired = START_CURSOR,
            desiredArtifact = DESIRED_ARTIFACT,
            appliedArtifact = null,
            cleanupTarget = null,
        )
        val reload = claim(
            index = 2,
            kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
            operation = AndroidHostCommandOperation.ApplyTunnelPreferences,
            target = APPLIED_CURSOR,
            desired = DESIRED_CURSOR,
            desiredArtifact = DESIRED_ARTIFACT,
            appliedArtifact = APPLIED_ARTIFACT,
            cleanupTarget = null,
        )
        val rollback = claim(
            index = 3,
            kind = AndroidHostCommandEffectKind.RollbackNativeTunnel,
            operation = AndroidHostCommandOperation.ApplyTunnelPreferences,
            target = FAILED_CURSOR,
            desired = APPLIED_CURSOR,
            desiredArtifact = APPLIED_ARTIFACT,
            appliedArtifact = APPLIED_ARTIFACT,
            cleanupTarget = null,
        )
        val stop = claim(
            index = 4,
            kind = AndroidHostCommandEffectKind.StopNativeTunnel,
            operation = AndroidHostCommandOperation.StopTunnel,
            target = APPLIED_CURSOR,
            desired = STOPPED_CURSOR,
            desiredArtifact = null,
            appliedArtifact = APPLIED_ARTIFACT,
            cleanupTarget = APPLIED_CURSOR,
        )
        val cleanup = claim(
            index = 5,
            kind = AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            operation = AndroidHostCommandOperation.StopTunnel,
            target = APPLIED_CURSOR,
            desired = null,
            desiredArtifact = null,
            appliedArtifact = APPLIED_ARTIFACT,
            cleanupTarget = APPLIED_CURSOR,
        )
        return listOf(
            NativeCase(
                kind = start.kind,
                claim = start,
                rollbackPredecessorArtifact = null,
                beforeOwner = null,
                successOwner = START_OWNER,
                failureOwner = null,
                releasedOwner = null,
                failureObservation =
                    AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
            ),
            NativeCase(
                kind = reload.kind,
                claim = reload,
                rollbackPredecessorArtifact = null,
                beforeOwner = APPLIED_OWNER,
                successOwner = DESIRED_OWNER,
                failureOwner = APPLIED_OWNER,
                releasedOwner = null,
                failureObservation =
                    AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained,
            ),
            NativeCase(
                kind = rollback.kind,
                claim = rollback,
                rollbackPredecessorArtifact = FAILED_ARTIFACT,
                beforeOwner = FAILED_OWNER,
                successOwner = APPLIED_OWNER,
                failureOwner = FAILED_OWNER,
                releasedOwner = null,
                failureObservation =
                    AndroidHostCommandNativeOwnerObservation.FailedDesiredOwnerRetained,
            ),
            NativeCase(
                kind = stop.kind,
                claim = stop,
                rollbackPredecessorArtifact = null,
                beforeOwner = APPLIED_OWNER,
                successOwner = null,
                failureOwner = APPLIED_OWNER,
                releasedOwner = APPLIED_OWNER,
                failureObservation =
                    AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
            ),
            NativeCase(
                kind = cleanup.kind,
                claim = cleanup,
                rollbackPredecessorArtifact = null,
                beforeOwner = APPLIED_OWNER,
                successOwner = null,
                failureOwner = APPLIED_OWNER,
                releasedOwner = APPLIED_OWNER,
                failureObservation =
                    AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
            ),
        )
    }

    private fun claim(
        index: Int,
        kind: AndroidHostCommandEffectKind,
        operation: AndroidHostCommandOperation,
        target: AndroidTunnelSessionCursor?,
        desired: AndroidTunnelSessionCursor?,
        desiredArtifact: AndroidTunnelArtifactDescriptor?,
        appliedArtifact: AndroidTunnelArtifactDescriptor?,
        cleanupTarget: AndroidTunnelSessionCursor?,
    ): AndroidHostCommandEffectClaim {
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${index.toString(16).repeat(32)}",
            operation = operation,
            payloadFingerprint = "sha256:${index.toString(16).repeat(64)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        return AndroidHostCommandEffectClaim(
            effectID = "e1:${index.toString(16).repeat(32)}",
            ordinal = index.toLong(),
            commandRef = ref,
            kind = kind,
            attempt = 1,
            leaseOwner = EPOCH.leaseOwner(),
            leaseUntilUnixMs = NOW + 30_000,
            targetSession = target,
            desiredSession = desired,
            desiredArtifact = desiredArtifact,
            appliedArtifact = appliedArtifact,
            cleanupTarget = cleanupTarget,
        )
    }

    private data class NativeCase(
        val kind: AndroidHostCommandEffectKind,
        val claim: AndroidHostCommandEffectClaim,
        val rollbackPredecessorArtifact: AndroidTunnelArtifactDescriptor?,
        val beforeOwner: AndroidTunnelArtifactOwner?,
        val successOwner: AndroidTunnelArtifactOwner?,
        val failureOwner: AndroidTunnelArtifactOwner?,
        val releasedOwner: AndroidTunnelArtifactOwner?,
        val failureObservation: AndroidHostCommandNativeOwnerObservation,
    )

    private companion object {
        const val NOW = 2_000_000L
        const val SERVICE_GENERATION = 7L
        const val RECEIPT_RESOURCE_REVISION = 9L
        const val RESOURCE_REVISION = 10L
        val EPOCH = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"a".repeat(64)}")
        val OTHER_EPOCH = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"b".repeat(64)}")
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"c".repeat(32)}", 3)
        val APPLIED_CURSOR = cursor("1", generation = 1, revision = 1, updated = NOW - 100)
        val START_CURSOR = cursor("a", generation = 1, revision = 1, updated = NOW - 95)
        val DESIRED_CURSOR = cursor("2", generation = 2, revision = 2, updated = NOW - 90)
        val FAILED_CURSOR = cursor("3", generation = 3, revision = 3, updated = NOW - 80)
        val STOPPED_CURSOR = cursor("4", generation = 4, revision = 4, updated = NOW - 70)
        val OTHER_CURSOR = cursor("5", generation = 5, revision = 5, updated = NOW - 60)
        val APPLIED_ARTIFACT = artifact("6", generation = 2, smartRouting = false)
        val DESIRED_ARTIFACT = artifact("7", generation = 3, smartRouting = true)
        val FAILED_ARTIFACT = artifact("8", generation = 4, smartRouting = true)
        val OTHER_ARTIFACT = artifact("9", generation = 5, smartRouting = false)
        val APPLIED_OWNER = AndroidTunnelArtifactOwner(APPLIED_CURSOR, APPLIED_ARTIFACT)
        val START_OWNER = AndroidTunnelArtifactOwner(START_CURSOR, DESIRED_ARTIFACT)
        val DESIRED_OWNER = AndroidTunnelArtifactOwner(DESIRED_CURSOR, DESIRED_ARTIFACT)
        val FAILED_OWNER = AndroidTunnelArtifactOwner(FAILED_CURSOR, FAILED_ARTIFACT)
        val OTHER_OWNER = AndroidTunnelArtifactOwner(OTHER_CURSOR, OTHER_ARTIFACT)

        fun cursor(
            digit: String,
            generation: Long,
            revision: Long,
            updated: Long,
        ) = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef(digit.repeat(64), generation),
            revision = revision,
            updatedUnixMs = updated,
        )

        fun artifact(
            digit: String,
            generation: Long,
            smartRouting: Boolean,
        ) = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(digit.repeat(64), 2),
            provenance = AndroidTunnelArtifactProvenance(
                AndroidCoreStateVersion(CORE_VERSION.lineage, generation),
                smartRouting,
            ),
        )

        val APPLY_KINDS = setOf(
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
        )
    }
}

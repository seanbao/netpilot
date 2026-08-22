package app.netpilot.android

import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDurableOutboxAuthoritativeAdaptersTest {
    @Test
    fun `nine-kind observation inventory is exact and fail-closed`() {
        val ports = AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().exactMap()

        assertEquals(enumValues<AndroidHostCommandEffectKind>().toSet(), ports.keys)
        assertEquals(9, ports.size)

        val unknown = unknownNativeStart()
        val proof = AndroidPlatformNineKindOutboxAuthoritativeObserver(
            AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed(),
        ).observe(
            AndroidPlatformOutboxObservationRequest(
                authority = unknown.authority,
                effect = unknown.authority.effect(START_NATIVE_ID),
                reason = AndroidPlatformOutboxObservationReason.ResolveUnknown,
                nowUnixMs = NOW + 11,
            ),
        )

        assertEquals(AndroidHostCommandEffectProofOutcome.Unknown, proof.outcome)
        assertTrue(proof.externalWitnessID?.startsWith("observer-unavailable:") == true)
        assertEquals(null, proof.nativeOwnerObservation)
        assertEquals(null, proof.desiredArtifact)
        assertEquals(null, proof.cleanupTarget)
        assertEquals(null, proof.permissionGranted)
    }

    @Test
    fun `expired native claim crosses Unknown CAS before authoritative Applied resolution`() {
        val scenario = claimedNativeStart(leaseUntilUnixMs = NOW + 10)
        val store = FakeStore(scenario.authority)
        val reasons = mutableListOf<AndroidPlatformOutboxObservationReason>()
        val startObserver = AndroidPlatformOutboxKindAuthoritativeObservationPort { request ->
            reasons += request.reason
            AndroidPlatformOutboxAuthoritativeObservation.Applied(
                externalWitnessID = "native-ledger:start-owner",
                desiredArtifact = scenario.desired.descriptor,
            )
        }
        val reconciler = reconciler(
            store,
            AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().copy(
                startNativeTunnel = startObserver,
            ),
        )

        val report = reconciler.reconcileOnce(NOW + 10)

        assertEquals(
            listOf(
                AndroidPlatformOutboxObservationReason.ExpiredClaim,
                AndroidPlatformOutboxObservationReason.ResolveUnknown,
            ),
            reasons,
        )
        assertEquals(2, store.commits.size)
        assertEquals(scenario.authority.hostStateVersion, store.transactions.first().expectedHostStateVersion)
        assertEquals(
            AndroidTunnelArtifactLifecycle.ownerFence(scenario.authority.host.artifactLifecycle),
            store.transactions.first().expectedArtifactFence,
        )
        assertEquals(store.commits.first().hostStateVersion, store.transactions.last().expectedHostStateVersion)
        assertEquals(
            AndroidHostCommandEffectState.Unknown,
            store.commits.first().effect(START_NATIVE_ID).state,
        )
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Unknown,
            store.commits.first().host.artifactLifecycle.phase,
        )
        assertEquals(
            AndroidHostCommandEffectState.Succeeded,
            store.current.effect(START_NATIVE_ID).state,
        )
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Stable,
            store.current.host.artifactLifecycle.phase,
        )
        assertEquals(scenario.desired.descriptor, store.current.host.artifactLifecycle.applied?.artifact)
        assertEquals(AndroidRuntimeApplyState.Applied, store.current.tunnelSession?.runtimeApply?.state)
        assertEquals(AndroidHostCommandState.Committed, store.current.command().state)
        assertEquals(
            listOf(
                AndroidPlatformOutboxReconciliationDisposition.ExpiredToUnknown,
                AndroidPlatformOutboxReconciliationDisposition.ResolvedSucceeded,
            ),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
    }

    @Test
    fun `authoritative NotApplied restores exact Prepared owner and publishes Ready only after CAS`() {
        val scenario = unknownNativeStart()
        val store = FakeStore(scenario.authority)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val reconciler = reconciler(
            store = store,
            ports = AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().copy(
                startNativeTunnel = AndroidPlatformOutboxKindAuthoritativeObservationPort {
                    AndroidPlatformOutboxAuthoritativeObservation.NotApplied(
                        "native-ledger:not-applied",
                    )
                },
            ),
            scheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler { ticket ->
                assertEquals(AndroidHostCommandEffectState.Ready, store.current.effect(ticket.effectID).state)
                scheduled += ticket
            },
        )

        val report = reconciler.reconcileOnce(NOW + 11)

        val ready = store.current.effect(START_NATIVE_ID)
        assertEquals(AndroidHostCommandEffectState.Ready, ready.state)
        assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied, ready.lastProof?.outcome)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, store.current.host.artifactLifecycle.phase)
        assertEquals(scenario.desired.descriptor, store.current.host.artifactLifecycle.prepared?.artifact)
        assertEquals(AndroidRuntimeApplyState.Pending, store.current.tunnelSession?.runtimeApply?.state)
        assertEquals(1, store.commits.size)
        assertEquals(1, scheduled.size)
        assertEquals(store.current.hostStateVersion, scheduled.single().committedHostStateVersion)
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.ResolvedReady),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
    }

    @Test
    fun `authoritative RuntimeLost commits Recovering then a cold claim keeps runtime owner absent`() {
        val scenario = unknownNativeStart()
        val store = FakeStore(scenario.authority)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val report = reconciler(
            store = store,
            ports = AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().copy(
                startNativeTunnel = AndroidPlatformOutboxKindAuthoritativeObservationPort {
                    AndroidPlatformOutboxAuthoritativeObservation.RuntimeLost(
                        externalWitnessID = "native-ledger:old-process-ended",
                        detail = "native Start resources ended with the previous process",
                    )
                },
            ),
            scheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler(scheduled::add),
        ).reconcileOnce(NOW + 11)

        val ready = store.current.effect(START_NATIVE_ID)
        assertEquals(AndroidHostCommandEffectState.Ready, ready.state)
        assertEquals(AndroidHostCommandEffectProofOutcome.RuntimeLost, ready.lastProof?.outcome)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, store.current.host.artifactLifecycle.phase)
        assertEquals(AndroidRuntimeApplyOutcome.pending(scenario.desired.descriptor.sourceStateVersion),
            store.current.tunnelSession?.runtimeApply)
        assertEquals(1, scheduled.size)
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.ResolvedRuntimeLost),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )

        val claimed = AndroidPlatformOutboxClaimCoordinator(
            AndroidPlatformStateRepository(store),
        ).claim(
            ticket = scheduled.single(),
            leaseOwner = "android-durable-host:pe1:${"a".repeat(64)}",
            leaseUntilUnixMs = NOW + 1_000,
            nowUnixMs = NOW + 12,
        ) as AndroidPlatformOutboxClaimResult.Claimed

        assertEquals(2L, claimed.claim.attempt)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, claimed.authority.host.artifactLifecycle.phase)
        assertEquals(AndroidRuntimeApplyOutcome.pending(scenario.desired.descriptor.sourceStateVersion),
            claimed.authority.tunnelSession?.runtimeApply)
    }

    @Test
    fun `production user Start process loss terminates stopped instead of replaying forever`() {
        val oldEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"c".repeat(64)}")
        val currentEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"d".repeat(64)}")
        val scenario = unknownNativeStart(oldEpoch.leaseOwner())
        val witness = "native-ledger:user-start-process-lost"
        val fence = supersededProcessFence(scenario, oldEpoch, currentEpoch, witness)
        val store = FakeStore(scenario.authority)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val runtimeObserver = AndroidPlatformNativeRuntimeStoreAuthoritativeObservationPort {
            AndroidPlatformNativeRuntimeProofObservation.RuntimeLost(
                externalWitnessID = witness,
                detail = "native Start did not settle before its process was replaced",
                expectedOwnerBefore = null,
                desiredOwner = AndroidTunnelArtifactOwner(
                    scenario.desired.cursor,
                    scenario.desired.descriptor,
                ),
                commitFence = fence,
            )
        }

        val report = reconciler(
            store = store,
            ports = AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed()
                .withNativeRuntime(runtimeObserver),
            scheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler(scheduled::add),
        ).reconcileOnce(NOW + 11)

        val effect = store.current.effect(START_NATIVE_ID)
        assertEquals(report.events.toString(), AndroidHostCommandEffectState.FailedTerminal, effect.state)
        assertEquals(AndroidHostCommandEffectProofOutcome.FailedTerminal, effect.lastProof?.outcome)
        assertEquals(
            AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
            effect.lastProof?.nativeOwnerObservation,
        )
        assertEquals(AndroidHostCommandState.RejectedTerminal, store.current.command().state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, store.current.host.artifactLifecycle.phase)
        assertEquals(AndroidTunnelSessionPhase.Stopped, store.current.tunnelSession?.phase)
        assertEquals(AndroidRuntimeApplyState.Failed, store.current.tunnelSession?.runtimeApply?.state)
        assertFalse(store.current.tunnelSession?.runtimeApply?.recoveryRequired ?: true)
        assertEquals(fence, store.transactions.single().nativeRuntimeFence)
        assertTrue(scheduled.isEmpty())
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.ResolvedFailedTerminal),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
    }

    @Test
    fun `RuntimeLost reconciliation carries the exact native fence into the Host CAS`() {
        val epoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"b".repeat(64)}")
        val scenario = unknownNativeStart(epoch.leaseOwner())
        val witness = "native-ledger:fenced-process-loss"
        val key = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
            scenario.claim,
            epoch,
            serviceGeneration = 7,
        )
        val fence = AndroidPlatformNativeRuntimeCommitFence(
            receiptKey = key,
            receiptPhase = AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost,
            receiptRecordedUnixMs = NOW + 10,
            processEpoch = epoch,
            serviceGeneration = 7,
            runtimeLifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
            resourceRevision = 4,
            runtimeUpdatedUnixMs = NOW + 10,
            externalWitnessID = witness,
        )
        val store = FakeStore(scenario.authority)
        val report = reconciler(
            store = store,
            ports = AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().copy(
                startNativeTunnel = AndroidPlatformOutboxKindAuthoritativeObservationPort {
                    AndroidPlatformOutboxAuthoritativeObservation.RuntimeLost(
                        externalWitnessID = witness,
                        detail = "native Start resources ended with the fenced process epoch",
                        nativeRuntimeFence = fence,
                    )
                },
            ),
        ).reconcileOnce(NOW + 11)

        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.ResolvedRuntimeLost),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
        val transaction = store.transactions.single()
        assertEquals(fence, transaction.nativeRuntimeFence)
        assertEquals(
            fence.fingerprint(),
            store.current.effect(START_NATIVE_ID).lastProof?.nativeRuntimeFenceFingerprint,
        )

        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            transaction.copy(
                nativeRuntimeFence = fence.copy(
                    externalWitnessID = "native-ledger:rebound-fence",
                ),
            )
        }
    }

    @Test
    fun `superseded old-process claim emits RuntimeLost and commits directly with current fence`() {
        val oldEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"c".repeat(64)}")
        val currentEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"d".repeat(64)}")
        val scenario = claimedNativeStart(
            leaseUntilUnixMs = NOW + 100,
            nativeLeaseOwner = oldEpoch.leaseOwner(),
        )
        val witness = "native-ledger:superseded-process"
        val fence = supersededProcessFence(
            scenario = scenario,
            receiptEpoch = oldEpoch,
            currentEpoch = currentEpoch,
            witness = witness,
        )
        val ports = AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().copy(
            startNativeTunnel = AndroidPlatformOutboxKindAuthoritativeObservationPort {
                AndroidPlatformOutboxAuthoritativeObservation.RuntimeLost(
                    externalWitnessID = witness,
                    detail = "native Start resources ended with the superseded process",
                    nativeRuntimeFence = fence,
                )
            },
        )
        val observer = AndroidPlatformNineKindOutboxAuthoritativeObserver(ports)

        val proof = observer.observe(
            AndroidPlatformOutboxObservationRequest(
                authority = scenario.authority,
                effect = scenario.authority.effect(START_NATIVE_ID),
                reason = AndroidPlatformOutboxObservationReason.SupersededProcessClaim,
                nowUnixMs = NOW + 6,
                supersedingProcessEpoch = currentEpoch,
            ),
        )

        assertEquals(AndroidHostCommandEffectProofOutcome.RuntimeLost, proof.outcome)
        assertEquals(scenario.claim, proof.claim)
        assertEquals(fence, proof.nativeRuntimeFence)
        assertEquals(witness, proof.externalWitnessID)
        assertEquals(
            AndroidHostCommandEffectState.Ready,
            AndroidHostCommandEffectPolicy.resolveSupersededProcessClaim(
                effect = scenario.authority.effect(START_NATIVE_ID),
                proof = proof,
                currentProcessEpoch = currentEpoch,
                nowUnixMs = NOW + 6,
            ).effect.state,
        )

        val store = FakeStore(scenario.authority)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val report = reconciler(
            store = store,
            ports = ports,
            scheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler(scheduled::add),
            claimSupersessionPolicy =
                AndroidPlatformNativeRuntimeProcessClaimSupersessionPolicy(currentEpoch),
        ).reconcileOnce(NOW + 6)

        assertEquals(report.events.toString(), 1, store.commits.size)
        assertEquals(fence, store.transactions.single().nativeRuntimeFence)
        assertEquals(AndroidHostCommandEffectState.Ready, store.current.effect(START_NATIVE_ID).state)
        assertEquals(
            AndroidHostCommandEffectProofOutcome.RuntimeLost,
            store.current.effect(START_NATIVE_ID).lastProof?.outcome,
        )
        assertEquals(
            fence.fingerprint(),
            store.current.effect(START_NATIVE_ID).lastProof?.nativeRuntimeFenceFingerprint,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering,
            store.current.host.artifactLifecycle.phase)
        assertEquals(
            AndroidRuntimeApplyOutcome.pending(scenario.desired.descriptor.sourceStateVersion),
            store.current.tunnelSession?.runtimeApply,
        )
        assertEquals(1, scheduled.size)
        assertEquals(0, report.activeClaimCount)
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.ResolvedRuntimeLost),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
    }

    @Test
    fun `superseded observation rejects missing and same current process epoch`() {
        val oldEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"e".repeat(64)}")
        val scenario = claimedNativeStart(
            leaseUntilUnixMs = NOW + 100,
            nativeLeaseOwner = oldEpoch.leaseOwner(),
        )
        val observer = AndroidPlatformNineKindOutboxAuthoritativeObserver(
            AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().copy(
                startNativeTunnel = AndroidPlatformOutboxKindAuthoritativeObservationPort {
                    error("invalid superseded-process request reached its external observer")
                },
            ),
        )

        assertThrows(AndroidPlatformOutboxAuthoritativeAdapterException::class.java) {
            observer.observe(
                AndroidPlatformOutboxObservationRequest(
                    authority = scenario.authority,
                    effect = scenario.authority.effect(START_NATIVE_ID),
                    reason = AndroidPlatformOutboxObservationReason.SupersededProcessClaim,
                    nowUnixMs = NOW + 6,
                ),
            )
        }
        assertThrows(AndroidPlatformOutboxAuthoritativeAdapterException::class.java) {
            observer.observe(
                AndroidPlatformOutboxObservationRequest(
                    authority = scenario.authority,
                    effect = scenario.authority.effect(START_NATIVE_ID),
                    reason = AndroidPlatformOutboxObservationReason.SupersededProcessClaim,
                    nowUnixMs = NOW + 6,
                    supersedingProcessEpoch = oldEpoch,
                ),
            )
        }
    }

    @Test
    fun `superseded observation rejects non-RuntimeLost outcome and missing or wrong fence`() {
        val oldEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"f".repeat(64)}")
        val currentEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"0".repeat(64)}")
        val otherEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"9".repeat(64)}")
        val scenario = claimedNativeStart(
            leaseUntilUnixMs = NOW + 100,
            nativeLeaseOwner = oldEpoch.leaseOwner(),
        )
        val witness = "native-ledger:invalid-supersession"
        val validFence = supersededProcessFence(
            scenario = scenario,
            receiptEpoch = oldEpoch,
            currentEpoch = currentEpoch,
            witness = witness,
        )

        fun observe(
            observation: AndroidPlatformOutboxAuthoritativeObservation,
        ): AndroidHostCommandEffectProof = AndroidPlatformNineKindOutboxAuthoritativeObserver(
            AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().copy(
                startNativeTunnel = AndroidPlatformOutboxKindAuthoritativeObservationPort {
                    observation
                },
            ),
        ).observe(
            AndroidPlatformOutboxObservationRequest(
                authority = scenario.authority,
                effect = scenario.authority.effect(START_NATIVE_ID),
                reason = AndroidPlatformOutboxObservationReason.SupersededProcessClaim,
                nowUnixMs = NOW + 6,
                supersedingProcessEpoch = currentEpoch,
            ),
        )

        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            observe(
                AndroidPlatformOutboxAuthoritativeObservation.NotApplied(
                    externalWitnessID = witness,
                    nativeRuntimeFence = validFence,
                ),
            )
        }
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            observe(
                AndroidPlatformOutboxAuthoritativeObservation.RuntimeLost(
                    externalWitnessID = witness,
                    detail = "superseded process has no exact native fence",
                ),
            )
        }
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            observe(
                AndroidPlatformOutboxAuthoritativeObservation.RuntimeLost(
                    externalWitnessID = witness,
                    detail = "native fence belongs to a different current process",
                    nativeRuntimeFence = supersededProcessFence(
                        scenario = scenario,
                        receiptEpoch = oldEpoch,
                        currentEpoch = otherEpoch,
                        witness = witness,
                    ),
                ),
            )
        }
    }

    @Test
    fun `StillUnknown is observation-only and missing exact owner evidence is rejected`() {
        val unknown = unknownNativeStart()
        val stillStore = FakeStore(unknown.authority)
        val still = reconciler(
            stillStore,
            AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().copy(
                startNativeTunnel = AndroidPlatformOutboxKindAuthoritativeObservationPort {
                    AndroidPlatformOutboxAuthoritativeObservation.StillUnknown(
                        "native-ledger:unavailable",
                        "native owner ledger has no exact observation",
                    )
                },
            ),
        ).reconcileOnce(NOW + 11)

        assertTrue(stillStore.commits.isEmpty())
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.StillUnknown),
            still.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )

        val invalidStore = FakeStore(unknown.authority)
        val invalid = reconciler(
            invalidStore,
            AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().copy(
                startNativeTunnel = AndroidPlatformOutboxKindAuthoritativeObservationPort {
                    // Native Start Applied must name the exact desired artifact owner.
                    AndroidPlatformOutboxAuthoritativeObservation.Applied("native-ledger:bad-owner")
                },
            ),
        ).reconcileOnce(NOW + 11)

        assertTrue(invalidStore.commits.isEmpty())
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.ObservationRejected),
            invalid.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
        assertEquals(AndroidHostCommandEffectState.Unknown, invalidStore.current.effect(START_NATIVE_ID).state)

        val wrongOwnerStore = FakeStore(unknown.authority)
        val wrongOwner = reconciler(
            wrongOwnerStore,
            AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().copy(
                startNativeTunnel = AndroidPlatformOutboxKindAuthoritativeObservationPort {
                    AndroidPlatformOutboxAuthoritativeObservation.FailedTerminal(
                        externalWitnessID = "native-ledger:wrong-owner",
                        detail = "native Start failed",
                        nativeOwnerObservation =
                            AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained,
                    )
                },
            ),
        ).reconcileOnce(NOW + 11)

        assertTrue(wrongOwnerStore.commits.isEmpty())
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.ObservationRejected),
            wrongOwner.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
    }

    private fun reconciler(
        store: FakeStore,
        ports: AndroidPlatformOutboxAuthoritativeObservationPorts,
        scheduler: AndroidPlatformOutboxReconciliationPostCommitScheduler =
            AndroidPlatformOutboxReconciliationPostCommitScheduler {},
        claimSupersessionPolicy: AndroidPlatformOutboxClaimSupersessionPolicy =
            AndroidPlatformNoOutboxClaimSupersessionPolicy,
    ) = AndroidPlatformDurableOutboxReconciler(
        repository = AndroidPlatformStateRepository(store),
        observer = AndroidPlatformNineKindOutboxAuthoritativeObserver(ports),
        resolver = AndroidPlatformPolicyOutboxAuthoritativeResolver(
            AndroidPlatformStateRepository(store),
        ),
        postCommitScheduler = scheduler,
        claimSupersessionPolicy = claimSupersessionPolicy,
    )

    private fun supersededProcessFence(
        scenario: Scenario,
        receiptEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        currentEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        witness: String,
    ): AndroidPlatformNativeRuntimeCommitFence = AndroidPlatformNativeRuntimeCommitFence(
        receiptKey = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
            scenario.claim,
            receiptEpoch,
            serviceGeneration = 7,
        ),
        receiptPhase = AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost,
        receiptRecordedUnixMs = NOW + 5,
        processEpoch = currentEpoch,
        serviceGeneration = null,
        runtimeLifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
        resourceRevision = 4,
        runtimeUpdatedUnixMs = NOW + 5,
        externalWitnessID = witness,
    )

    private fun unknownNativeStart(
        nativeLeaseOwner: String = "authoritative-test",
    ): Scenario {
        val claimed = claimedNativeStart(
            leaseUntilUnixMs = NOW + 10,
            nativeLeaseOwner = nativeLeaseOwner,
        )
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claimed.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
            ),
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = NOW + 10,
            externalWitnessID = "native-ledger:expired",
            detail = "native Start outcome is uncertain",
        )
        val transition = AndroidPlatformStateAuthorityTransitionPolicy.expireNativeStartToUnknown(
            current = claimed.authority,
            unknownProof = proof,
            desired = claimed.desired,
            nowUnixMs = NOW + 10,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        return claimed.copy(authority = transition.transaction.authority)
    }

    private fun claimedNativeStart(
        leaseUntilUnixMs: Long,
        nativeLeaseOwner: String = "authoritative-test",
    ): Scenario {
        val desired = desired()
        val initial = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = version(1),
                tunnelSession = null,
                preferences = AndroidPlatformPreferences("zh-CN", true, 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 0,
            ),
        )
        val command = startCommand()
        val reserved = (AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            initial,
            command,
            PREPARE_ID,
            NOW,
        ) as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority
        val prepareClaim = claim(reserved, PREPARE_ID, NOW + 1, NOW + 1_000)
        val prepareProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                prepareClaim.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = prepareClaim.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = NOW + 2,
            desiredArtifact = desired.descriptor,
            externalWitnessID = "core:artifact:prepared",
        )
        val dispatched = (AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(
            current = prepareClaim.authority,
            prepareProof = prepareProof,
            desired = desired,
            permissionRoute = AndroidPlatformStartPermissionRoute.AlreadyGranted(START_NATIVE_ID),
            nowUnixMs = NOW + 3,
        ) as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority
        val nativeClaim = claim(
            dispatched,
            START_NATIVE_ID,
            NOW + 4,
            leaseUntilUnixMs,
            nativeLeaseOwner,
        )
        return Scenario(nativeClaim.authority, nativeClaim.claim, desired)
    }

    private fun claim(
        authority: AndroidPlatformStateAuthority,
        effectID: String,
        nowUnixMs: Long,
        leaseUntilUnixMs: Long,
        leaseOwner: String = "authoritative-test",
    ): Claimed {
        val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = authority.host,
            effectID = effectID,
            leaseOwner = leaseOwner,
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = nowUnixMs,
        )
        return Claimed(authority.copy(host = candidate.next), requireNotNull(candidate.claim))
    }

    private fun startCommand(): AndroidHostCommandRecord {
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"1".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray())}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = null,
        )
    }

    private fun desired(): AndroidPlatformTunnelSessionMaterialization {
        val config = "{\"mode\":\"rule\"}"
        val bytes = config.toByteArray()
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = DESIRED,
            descriptor = AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(CORE_VERSION, smartRouting = true),
            ),
            config = config,
            profileID = "profile-start",
            clashPort = 7890,
        )
    }

    private fun AndroidPlatformStateAuthority.effect(effectID: String): AndroidHostCommandEffect =
        host.effectHistories.values.flatten().single { it.effectID == effectID }

    private fun AndroidPlatformStateAuthority.command(): AndroidHostCommandRecord =
        host.commands.values.single()

    private fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

    private data class Claimed(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private data class Scenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
        val desired: AndroidPlatformTunnelSessionMaterialization,
    )

    private class FakeStore(initial: AndroidPlatformStateAuthority) : AndroidPlatformStateStore {
        var current = initial
            private set
        val commits = mutableListOf<AndroidPlatformStateAuthority>()
        val transactions = mutableListOf<AndroidPlatformStateAuthorityCommit>()

        override fun load(): AndroidPlatformStateAuthority = current

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            if (
                candidate.expectedHostStateVersion != current.hostStateVersion ||
                candidate.expectedArtifactFence !=
                AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.hostStateVersion)
            }
            current = candidate.authority
            transactions += candidate
            commits += current
            return AndroidPlatformStateCommitResult.Committed(current.hostStateVersion)
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult =
            AndroidPlatformPermissionResultCommitResult.Conflict(current.hostStateVersion)

        override fun close() = Unit
    }

    private companion object {
        const val NOW = 2_000_000L
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        val CORE_VERSION = AndroidCoreStateVersion("s1:22222222222222222222222222222222", 7)
        val DESIRED = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("a".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW + 1,
        )
        const val PREPARE_ID = "e1:11111111111111111111111111111111"
        const val START_NATIVE_ID = "e1:33333333333333333333333333333333"

        fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
            .digest(bytes)
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
    }
}

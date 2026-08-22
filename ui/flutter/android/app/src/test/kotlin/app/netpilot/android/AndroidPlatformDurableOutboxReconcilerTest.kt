package app.netpilot.android

import java.io.IOException
import java.security.MessageDigest
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDurableOutboxReconcilerTest {
    @Test
    fun `terminal proof commit runs the durable lifecycle continuation scan`() {
        val unknown = addUnknown(baseline(), index = 8, createdUnixMs = NOW - 8_000)
        val store = FakeStore(unknown.authority)
        var lifecycleScans = 0

        val report = reconciler(
            store = store,
            observer = outcomeObserver(AndroidHostCommandEffectProofOutcome.Succeeded),
            postCommitLifecycleScan = {
                lifecycleScans += 1
                false
            },
        ).reconcileOnce(NOW)

        assertFalse(report.events.toString(), report.aborted)
        assertEquals(1, lifecycleScans)
        assertEquals(AndroidHostCommandEffectState.Succeeded, store.current.effect(unknown.claim.effectID).state)
    }

    @Test
    fun `old process active native claim resolves RuntimeLost in one fenced CAS`() {
        val fixture = claimedNativeStart(OLD_EPOCH, NOW + 1_000)
        val store = FakeStore(fixture.authority, artifacts = fixture.artifacts)
        val fence = supersedingRuntimeFence(fixture.claim)
        val observed = mutableListOf<AndroidPlatformOutboxObservationRequest>()
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val report = reconciler(
            store = store,
            observer = AndroidPlatformOutboxSideEffectObservationPort { request ->
                observed += request
                runtimeLostProof(request.effect, fence)
            },
            resolver = AndroidPlatformPolicyOutboxAuthoritativeResolver(
                AndroidPlatformStateRepository(store),
            ),
            scheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler(scheduled::add),
            claimSupersessionPolicy =
                AndroidPlatformNativeRuntimeProcessClaimSupersessionPolicy(CURRENT_EPOCH),
        ).reconcileOnce(NOW)

        assertFalse(report.events.toString(), report.aborted)
        assertEquals(1, report.eligibleEffectCount)
        assertEquals(0, report.activeClaimCount)
        assertEquals(null, report.earliestActiveClaimLeaseUntilUnixMs)
        assertEquals(1, observed.size)
        assertEquals(
            AndroidPlatformOutboxObservationReason.SupersededProcessClaim,
            observed.single().reason,
        )
        assertEquals(CURRENT_EPOCH, observed.single().supersedingProcessEpoch)
        assertEquals(1, store.successfulCommits)
        assertEquals(fence, store.commitCandidates.single().nativeRuntimeFence)
        val resolved = store.current.effect(fixture.claim.effectID)
        assertEquals(AndroidHostCommandEffectState.Ready, resolved.state)
        assertEquals(AndroidHostCommandEffectProofOutcome.RuntimeLost, resolved.lastProof?.outcome)
        assertEquals(fence.fingerprint(), resolved.lastProof?.nativeRuntimeFenceFingerprint)
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Recovering,
            store.current.host.artifactLifecycle.phase,
        )
        assertEquals(1, scheduled.size)
        assertEquals(fixture.claim.effectID, scheduled.single().effectID)
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.ResolvedRuntimeLost),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
    }

    @Test
    fun `reserved Stop promotion runs before a recovered native Start wake`() {
        val fixture = claimedNativeStart(OLD_EPOCH, NOW + 1_000)
        val stop = nativeStopCommand()
        val reserved = (
            AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
                current = fixture.authority,
                command = stop,
                stopEffectID = NATIVE_STOP_EFFECT_ID,
                stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                    stop.ref,
                    NATIVE_DESIRED_CURSOR,
                    NOW - 10,
                ),
                nowUnixMs = NOW - 10,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val store = FakeStore(reserved, artifacts = fixture.artifacts)
        val repository = AndroidPlatformStateRepository(store)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val fence = supersedingRuntimeFence(fixture.claim)

        val report = AndroidPlatformDurableOutboxReconciler(
            repository = repository,
            observer = AndroidPlatformOutboxSideEffectObservationPort { request ->
                runtimeLostProof(request.effect, fence)
            },
            resolver = AndroidPlatformPolicyOutboxAuthoritativeResolver(repository),
            postCommitScheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler(
                scheduled::add,
            ),
            postCommitLifecycleScan = {
                val promoted = repository.applyAuthorityTransition { current ->
                    AndroidPlatformStopAuthorityTransitionPolicy.promoteReservedStop(
                        current = current,
                        nowUnixMs = NOW + 1,
                    )
                }
                promoted.postCommitWork?.let(scheduled::add)
                promoted.committed
            },
            claimSupersessionPolicy =
                AndroidPlatformNativeRuntimeProcessClaimSupersessionPolicy(CURRENT_EPOCH),
        ).reconcileOnce(NOW)

        assertFalse(report.events.toString(), report.aborted)
        assertEquals(2, store.successfulCommits)
        assertEquals(AndroidTunnelSessionPhase.Stopped, store.current.tunnelSession?.phase)
        assertEquals(null, store.current.host.lifecycleOwnership.reservedStop)
        assertTrue(scheduled.isEmpty())
        assertEquals(
            AndroidHostCommandState.Committed,
            store.current.host.commands.getValue(stop.ref.logicalID).state,
        )
        assertEquals(
            AndroidHostCommandEffectState.Cancelled,
            store.current.effect(fixture.claim.effectID).state,
        )
    }

    @Test
    fun `owner-free new process settles lost Start and reserved Stop before or after lease expiry`() {
        for (leaseUntil in listOf(NOW + 1_000, NOW)) {
            val fixture = claimedNativeStart(OLD_EPOCH, leaseUntil)
            val stop = nativeStopCommand()
            val reserved = AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
                current = fixture.authority,
                command = stop,
                stopEffectID = NATIVE_STOP_EFFECT_ID,
                stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                    stop.ref, NATIVE_DESIRED_CURSOR, NOW - 10,
                ),
                nowUnixMs = NOW - 10,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            val store = FakeStore(reserved.transaction.authority, artifacts = fixture.artifacts)
            val fence = supersedingRuntimeFence(fixture.claim).copy(
                receiptPhase = AndroidPlatformNativeRuntimeReceiptPhase.Unknown,
            )
            val receipt = AndroidPlatformNativeRuntimeReceipt(
                key = fence.receiptKey,
                phase = fence.receiptPhase,
                resourceRevision = fence.resourceRevision - 2,
                recordedUnixMs = fence.receiptRecordedUnixMs,
                externalWitnessID = fence.externalWitnessID,
                detail = "old native Start ended without complete cleanup evidence",
            )
            val live = AndroidPlatformNativeRuntimeLiveSnapshot(
                currentProcessEpoch = CURRENT_EPOCH,
                serviceIdentityBefore = null,
                serviceIdentityAfter = null,
                resourceRevisionBefore = fence.resourceRevision,
                resourceRevisionAfter = fence.resourceRevision,
                resources = AndroidPlatformNativeRuntimeResourceVector.noService(),
                observedUnixMs = NOW,
                externalWitnessID = "resource-observation:current-process-empty",
            )
            val observer = AndroidPlatformNineKindOutboxAuthoritativeObserver(
                AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().withNativeRuntime(
                    AndroidPlatformNativeRuntimeStoreAuthoritativeObservationPort {
                        AndroidPlatformNativeRuntimeProofPolicy.observe(
                            claim = fixture.claim,
                            rollbackPredecessorArtifact = null,
                            receipt = receipt,
                            live = live,
                            commitFence = fence,
                        )
                    },
                ),
            )
            val report = reconciler(
                store = store,
                observer = observer,
                resolver = AndroidPlatformPolicyOutboxAuthoritativeResolver(AndroidPlatformStateRepository(store)),
                scheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler {
                    error("no native work may be reissued after this Stop")
                },
                claimSupersessionPolicy = AndroidPlatformNativeRuntimeProcessClaimSupersessionPolicy(CURRENT_EPOCH),
            ).reconcileOnce(NOW)

            val leaseExpired = leaseUntil == NOW
            val expectedDispositions = buildList {
                if (leaseExpired) add(AndroidPlatformOutboxReconciliationDisposition.ExpiredToUnknown)
                add(AndroidPlatformOutboxReconciliationDisposition.ResolvedFailedTerminal)
            }
            assertFalse(report.events.toString(), report.aborted)
            assertEquals(expectedDispositions, report.events.map { it.disposition })
            assertEquals(if (leaseExpired) 2 else 1, store.successfulCommits)
            assertEquals(fence, store.commitCandidates.last().nativeRuntimeFence)
            assertEquals(AndroidTunnelSessionPhase.Stopped, store.current.tunnelSession?.phase)
            assertEquals(null, store.current.host.lifecycleOwnership.reservedStop)
            assertEquals(null, store.current.host.lifecycleOwnership.executionOwner)
            assertEquals(AndroidHostCommandState.Committed, store.current.host.commands.getValue(stop.ref.logicalID).state)
            assertEquals(AndroidHostCommandEffectState.FailedTerminal, store.current.effect(fixture.claim.effectID).state)
            assertEquals(fixture.authority.preferences, store.current.preferences)
        }
    }

    @Test
    fun `same process active native claim remains leased and is never observed`() {
        val fixture = claimedNativeStart(CURRENT_EPOCH, NOW + 1_000)
        val store = FakeStore(fixture.authority, artifacts = fixture.artifacts)
        var observations = 0
        val report = reconciler(
            store = store,
            observer = AndroidPlatformOutboxSideEffectObservationPort {
                observations += 1
                error("same-process active claim must not be observed")
            },
            resolver = AndroidPlatformPolicyOutboxAuthoritativeResolver(
                AndroidPlatformStateRepository(store),
            ),
            claimSupersessionPolicy =
                AndroidPlatformNativeRuntimeProcessClaimSupersessionPolicy(CURRENT_EPOCH),
        ).reconcileOnce(NOW)

        assertFalse(report.aborted)
        assertEquals(0, report.eligibleEffectCount)
        assertEquals(1, report.activeClaimCount)
        assertEquals(NOW + 1_000, report.earliestActiveClaimLeaseUntilUnixMs)
        assertEquals(0, observations)
        assertEquals(0, store.commitAttempts)
        assertTrue(report.events.isEmpty())
        assertEquals(
            AndroidHostCommandEffectState.Claimed,
            store.current.effect(fixture.claim.effectID).state,
        )
    }

    @Test
    fun `old process claim at lease boundary still crosses the two phase Unknown fence`() {
        val fixture = claimedNativeStart(OLD_EPOCH, NOW)
        val store = FakeStore(fixture.authority, artifacts = fixture.artifacts)
        val fence = supersedingRuntimeFence(fixture.claim)
        val reasons = mutableListOf<AndroidPlatformOutboxObservationReason>()
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val report = reconciler(
            store = store,
            observer = AndroidPlatformOutboxSideEffectObservationPort { request ->
                reasons += request.reason
                when (request.reason) {
                    AndroidPlatformOutboxObservationReason.ExpiredClaim -> proof(
                        request.effect,
                        AndroidHostCommandEffectProofOutcome.Unknown,
                        "expired-old-process",
                    )
                    AndroidPlatformOutboxObservationReason.ResolveUnknown ->
                        runtimeLostProof(request.effect, fence)
                    AndroidPlatformOutboxObservationReason.SupersededProcessClaim ->
                        error("lease-boundary claim must use the expired path")
                }
            },
            resolver = AndroidPlatformPolicyOutboxAuthoritativeResolver(
                AndroidPlatformStateRepository(store),
            ),
            scheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler(scheduled::add),
            claimSupersessionPolicy =
                AndroidPlatformNativeRuntimeProcessClaimSupersessionPolicy(CURRENT_EPOCH),
        ).reconcileOnce(NOW)

        assertFalse(report.aborted)
        assertEquals(
            listOf(
                AndroidPlatformOutboxObservationReason.ExpiredClaim,
                AndroidPlatformOutboxObservationReason.ResolveUnknown,
            ),
            reasons,
        )
        assertEquals(2, store.successfulCommits)
        assertEquals(null, store.commitCandidates[0].nativeRuntimeFence)
        assertEquals(fence, store.commitCandidates[1].nativeRuntimeFence)
        assertEquals(
            AndroidHostCommandEffectState.Ready,
            store.current.effect(fixture.claim.effectID).state,
        )
        assertEquals(1, scheduled.size)
        assertEquals(
            listOf(
                AndroidPlatformOutboxReconciliationDisposition.ExpiredToUnknown,
                AndroidPlatformOutboxReconciliationDisposition.ResolvedRuntimeLost,
            ),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
    }

    @Test
    fun `expired boundary commits Unknown before positive resolution and skips active claims`() {
        var authority = baseline()
        val expired = addClaimed(
            authority = authority,
            index = 1,
            leaseUntilUnixMs = NOW,
        )
        authority = expired.authority
        val active = addClaimed(
            authority = authority,
            index = 2,
            leaseUntilUnixMs = NOW + 1,
        )
        authority = active.authority
        val store = FakeStore(authority)
        val observations = mutableListOf<Observed>()
        val resolver = PolicyResolver()
        val reconciler = reconciler(
            store = store,
            resolver = resolver,
            observer = AndroidPlatformOutboxSideEffectObservationPort { request ->
                observations += Observed(
                    request.effect.effectID,
                    request.effect.state,
                    request.reason,
                )
                when (request.reason) {
                    AndroidPlatformOutboxObservationReason.ExpiredClaim -> proof(
                        request.effect,
                        AndroidHostCommandEffectProofOutcome.Unknown,
                        "expired-observation",
                    )
                    AndroidPlatformOutboxObservationReason.ResolveUnknown -> proof(
                        request.effect,
                        AndroidHostCommandEffectProofOutcome.Succeeded,
                        "positive-observation",
                    )
                    AndroidPlatformOutboxObservationReason.SupersededProcessClaim ->
                        error("fixture has no superseded process claim")
                }
            },
        )

        val report = reconciler.reconcileOnce(NOW)

        assertFalse(report.aborted)
        assertEquals(1, report.authoritySnapshotCount)
        assertEquals(1, report.eligibleEffectCount)
        assertEquals(1, report.activeClaimCount)
        assertEquals(
            listOf(
                Observed(
                    expired.claim.effectID,
                    AndroidHostCommandEffectState.Claimed,
                    AndroidPlatformOutboxObservationReason.ExpiredClaim,
                ),
                Observed(
                    expired.claim.effectID,
                    AndroidHostCommandEffectState.Unknown,
                    AndroidPlatformOutboxObservationReason.ResolveUnknown,
                ),
            ),
            observations,
        )
        assertEquals(2, store.successfulCommits)
        assertEquals(
            listOf(
                AndroidPlatformOutboxReconciliationDisposition.ExpiredToUnknown,
                AndroidPlatformOutboxReconciliationDisposition.ResolvedSucceeded,
            ),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
        assertEquals(
            AndroidHostCommandEffectState.Succeeded,
            store.current.effect(expired.claim.effectID).state,
        )
        assertEquals(
            AndroidHostCommandEffectState.Claimed,
            store.current.effect(active.claim.effectID).state,
        )
        assertEquals(1, resolver.expiryCalls)
        assertEquals(1, resolver.resolutionCalls)
    }

    @Test
    fun `bounded pass uses stable order and a still Unknown observation is report only`() {
        var authority = baseline()
        // Insert the lexically later command first. Stable order is based on retained creation time.
        val later = addUnknown(authority, index = 2, createdUnixMs = NOW - 5_000)
        authority = later.authority
        val earlier = addUnknown(authority, index = 1, createdUnixMs = NOW - 9_000)
        authority = earlier.authority
        val store = FakeStore(authority)
        val observed = mutableListOf<String>()
        val reconciler = reconciler(
            store = store,
            observer = AndroidPlatformOutboxSideEffectObservationPort { request ->
                observed += request.effect.effectID
                proof(
                    request.effect,
                    AndroidHostCommandEffectProofOutcome.Unknown,
                    "still-unknown",
                )
            },
            limits = AndroidPlatformOutboxReconcilerLimits(maxEffectsPerPass = 1),
        )

        val report = reconciler.reconcileOnce(NOW)

        assertEquals(listOf(earlier.claim.effectID), observed)
        assertEquals(2, report.eligibleEffectCount)
        assertEquals(1, report.truncatedEffectCount)
        assertEquals(0, store.commitAttempts)
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.StillUnknown),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
        assertEquals(
            AndroidHostCommandEffectState.Unknown,
            store.current.effect(earlier.claim.effectID).state,
        )
    }

    @Test
    fun `NotApplied becomes Ready and wakes only after commit while a later pass is a no-op`() {
        val fixture = addUnknown(baseline(), index = 1)
        val store = FakeStore(fixture.authority)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val reconciler = reconciler(
            store = store,
            observer = outcomeObserver(AndroidHostCommandEffectProofOutcome.NotApplied),
            scheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler { ticket ->
                assertEquals(1, store.successfulCommits)
                assertEquals(
                    AndroidHostCommandEffectState.Ready,
                    store.current.effect(ticket.effectID).state,
                )
                scheduled += ticket
            },
        )

        val first = reconciler.reconcileOnce(NOW)

        assertEquals(
            AndroidHostCommandEffectState.Ready,
            store.current.effect(fixture.claim.effectID).state,
        )
        assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied, store.current
            .effect(fixture.claim.effectID).lastProof?.outcome)
        assertEquals(1, scheduled.size)
        assertEquals(fixture.claim.effectID, scheduled.single().effectID)
        assertEquals(store.current.hostStateVersion, scheduled.single().committedHostStateVersion)
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.ResolvedReady),
            first.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )

        val replay = reconciler.reconcileOnce(NOW)

        assertEquals(0, replay.eligibleEffectCount)
        assertTrue(replay.events.isEmpty())
        assertEquals(1, store.successfulCommits)
        assertEquals(1, scheduled.size)
    }

    @Test
    fun `terminal proof uses aggregate resolution and preserves the exact failure evidence`() {
        val fixture = addUnknown(baseline(), index = 1)
        val store = FakeStore(fixture.authority)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val report = reconciler(
            store = store,
            observer = outcomeObserver(AndroidHostCommandEffectProofOutcome.FailedTerminal),
            scheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler(scheduled::add),
        ).reconcileOnce(NOW)

        val effect = store.current.effect(fixture.claim.effectID)
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, effect.state)
        assertEquals(AndroidHostCommandEffectProofOutcome.FailedTerminal, effect.lastProof?.outcome)
        assertEquals("authoritative terminal failure", effect.detail)
        assertTrue(scheduled.isEmpty())
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.ResolvedFailedTerminal),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
    }

    @Test
    fun `tampered claim proof is rejected before resolver or Store mutation`() {
        val fixture = addUnknown(baseline(), index = 1)
        val store = FakeStore(fixture.authority)
        val resolver = PolicyResolver()
        val report = reconciler(
            store = store,
            resolver = resolver,
            observer = AndroidPlatformOutboxSideEffectObservationPort { request ->
                proof(
                    request.effect,
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                    "tampered-proof",
                ).let { valid ->
                    valid.copy(claim = valid.claim.copy(attempt = valid.claim.attempt + 1))
                }
            },
        ).reconcileOnce(NOW)

        assertEquals(0, resolver.resolutionCalls)
        assertEquals(0, store.commitAttempts)
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.ObservationRejected),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
        assertEquals(
            AndroidHostCommandEffectState.Unknown,
            store.current.effect(fixture.claim.effectID).state,
        )
    }

    @Test
    fun `resolver replay and tampered expiry projection fail closed`() {
        val unknown = addUnknown(baseline(), index = 1)
        val unknownStore = FakeStore(unknown.authority)
        val replayResolver = object : AndroidPlatformOutboxAuthoritativeResolver {
            override fun projectExpiredClaim(
                request: AndroidPlatformOutboxExpiredClaimProjectionRequest,
            ): AndroidPlatformStateAuthority = request.current.copy(host = request.hostCandidate.next)

            override fun resolveUnknown(
                request: AndroidPlatformOutboxResolutionRequest,
            ): AndroidPlatformStateAuthorityTransition =
                AndroidPlatformStateAuthorityTransition.Replay(request.current)

            override fun resolveSupersededProcessClaim(
                request: AndroidPlatformOutboxResolutionRequest,
            ): AndroidPlatformStateAuthorityTransition = error("must not resolve superseded claim")
        }
        val replayReport = reconciler(
            store = unknownStore,
            resolver = replayResolver,
            observer = outcomeObserver(AndroidHostCommandEffectProofOutcome.Succeeded),
        ).reconcileOnce(NOW)

        assertEquals(0, unknownStore.commitAttempts)
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.ResolverRejected),
            replayReport.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )

        val claimed = addClaimed(baseline(), index = 2, leaseUntilUnixMs = NOW)
        val claimedStore = FakeStore(claimed.authority)
        val tamperedProjector = object : AndroidPlatformOutboxAuthoritativeResolver {
            override fun projectExpiredClaim(
                request: AndroidPlatformOutboxExpiredClaimProjectionRequest,
            ): AndroidPlatformStateAuthority = request.current

            override fun resolveUnknown(
                request: AndroidPlatformOutboxResolutionRequest,
            ): AndroidPlatformStateAuthorityTransition = error("must not resolve")

            override fun resolveSupersededProcessClaim(
                request: AndroidPlatformOutboxResolutionRequest,
            ): AndroidPlatformStateAuthorityTransition = error("must not resolve superseded claim")
        }
        val projectionReport = reconciler(
            store = claimedStore,
            resolver = tamperedProjector,
            observer = AndroidPlatformOutboxSideEffectObservationPort { request ->
                proof(request.effect, AndroidHostCommandEffectProofOutcome.Unknown, "expiry")
            },
        ).reconcileOnce(NOW)

        assertEquals(0, claimedStore.commitAttempts)
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.AuthorityProjectionRejected),
            projectionReport.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
        assertEquals(
            AndroidHostCommandEffectState.Claimed,
            claimedStore.current.effect(claimed.claim.effectID).state,
        )
    }

    @Test
    fun `CAS conflict refreshes complete Authority once and revalidates fresh proof`() {
        val fixture = addUnknown(baseline(), index = 1)
        val store = FakeStore(fixture.authority, commitMode = CommitMode.ConflictOnce)
        var observationCalls = 0
        val report = reconciler(
            store = store,
            observer = AndroidPlatformOutboxSideEffectObservationPort { request ->
                observationCalls += 1
                proof(
                    request.effect,
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                    "rebase-$observationCalls",
                )
            },
        ).reconcileOnce(NOW)

        assertFalse(report.aborted)
        assertEquals(2, report.authoritySnapshotCount)
        assertEquals(2, observationCalls)
        assertEquals(2, store.commitAttempts)
        assertEquals(1, store.successfulCommits)
        assertEquals(
            AndroidHostCommandEffectState.Succeeded,
            store.current.effect(fixture.claim.effectID).state,
        )
        assertEquals(
            listOf(
                AndroidPlatformOutboxReconciliationDisposition.CasConflictRebased,
                AndroidPlatformOutboxReconciliationDisposition.ResolvedSucceeded,
            ),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
    }

    @Test
    fun `resolution planning and commit share the Repository owner against direct writers`() {
        val fixture = addUnknown(baseline(), index = 1)
        val resolverEntered = CountDownLatch(1)
        val releaseResolver = CountDownLatch(1)
        val storeCommitEntered = CountDownLatch(1)
        val store = FakeStore(fixture.authority).apply {
            commitEnteredAction = storeCommitEntered::countDown
        }
        val repository = AndroidPlatformStateRepository(store)
        val delegate = PolicyResolver()
        val resolver = object : AndroidPlatformOutboxAuthoritativeResolver {
            override fun projectExpiredClaim(
                request: AndroidPlatformOutboxExpiredClaimProjectionRequest,
            ): AndroidPlatformStateAuthority = delegate.projectExpiredClaim(request)

            override fun resolveUnknown(
                request: AndroidPlatformOutboxResolutionRequest,
            ): AndroidPlatformStateAuthorityTransition {
                resolverEntered.countDown()
                check(releaseResolver.await(5, TimeUnit.SECONDS)) {
                    "timed out waiting to release authoritative resolution"
                }
                return delegate.resolveUnknown(request)
            }

            override fun resolveSupersededProcessClaim(
                request: AndroidPlatformOutboxResolutionRequest,
            ): AndroidPlatformStateAuthorityTransition =
                error("fixture has no superseded process claim")
        }
        val reconciler = AndroidPlatformDurableOutboxReconciler(
            repository = repository,
            observer = outcomeObserver(AndroidHostCommandEffectProofOutcome.Succeeded),
            resolver = resolver,
            postCommitScheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler { },
        )
        val current = fixture.authority
        val competingVersion = AndroidHostStateVersion(
            current.hostStateVersion.lineage,
            current.hostStateVersion.generation + 1,
        )
        val competing = AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = current.hostStateVersion,
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                current.host.artifactLifecycle,
            ),
            authority = current.copy(host = current.host.copy(version = competingVersion)),
        )
        val executor = Executors.newFixedThreadPool(2)

        try {
            val atomic = executor.submit<AndroidPlatformOutboxReconciliationReport> {
                reconciler.reconcileOnce(NOW)
            }
            assertTrue(resolverEntered.await(2, TimeUnit.SECONDS))
            val directStarted = CountDownLatch(1)
            val direct = executor.submit<Result<AndroidPlatformStateAuthority>> {
                directStarted.countDown()
                runCatching { repository.commit(competing) }
            }
            assertTrue(directStarted.await(2, TimeUnit.SECONDS))

            assertFalse(storeCommitEntered.await(250, TimeUnit.MILLISECONDS))
            releaseResolver.countDown()

            assertFalse(atomic.get(2, TimeUnit.SECONDS).aborted)
            assertTrue(
                direct.get(2, TimeUnit.SECONDS).exceptionOrNull() is
                    AndroidPlatformStateConflictException,
            )
            assertEquals(2, store.commitAttempts)
            assertEquals(1, store.successfulCommits)
            assertEquals(
                AndroidHostCommandEffectState.Succeeded,
                store.current.effect(fixture.claim.effectID).state,
            )
        } finally {
            releaseResolver.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `resolver preparation stays outside owner and actor replans against its winner`() {
        val fixture = addUnknown(baseline(), index = 1)
        val preparationEntered = CountDownLatch(1)
        val releasePreparation = CountDownLatch(1)
        val store = FakeStore(fixture.authority)
        val repository = AndroidPlatformStateRepository(store)
        val delegate = PolicyResolver()
        val resolver = object : AndroidPlatformOutboxAuthoritativeResolver {
            override fun prepare(
                request: AndroidPlatformOutboxAuthoritativePreparationRequest,
            ): AndroidPlatformOutboxAuthoritativePreparation {
                preparationEntered.countDown()
                check(releasePreparation.await(5, TimeUnit.SECONDS)) {
                    "timed out waiting to release authoritative preparation"
                }
                return AndroidPlatformOutboxAuthoritativePreparation.None
            }

            override fun projectExpiredClaim(
                request: AndroidPlatformOutboxExpiredClaimProjectionRequest,
            ): AndroidPlatformStateAuthority = delegate.projectExpiredClaim(request)

            override fun resolveUnknown(
                request: AndroidPlatformOutboxResolutionRequest,
            ): AndroidPlatformStateAuthorityTransition = delegate.resolveUnknown(request)

            override fun resolveSupersededProcessClaim(
                request: AndroidPlatformOutboxResolutionRequest,
            ): AndroidPlatformStateAuthorityTransition =
                error("fixture has no superseded process claim")
        }
        val reconciler = AndroidPlatformDurableOutboxReconciler(
            repository = repository,
            observer = outcomeObserver(AndroidHostCommandEffectProofOutcome.Succeeded),
            resolver = resolver,
            postCommitScheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler { },
        )
        val current = fixture.authority
        val competingVersion = AndroidHostStateVersion(
            current.hostStateVersion.lineage,
            current.hostStateVersion.generation + 1,
        )
        val competing = AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = current.hostStateVersion,
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                current.host.artifactLifecycle,
            ),
            authority = current.copy(host = current.host.copy(version = competingVersion)),
        )
        val executor = Executors.newFixedThreadPool(2)

        try {
            val atomic = executor.submit<AndroidPlatformOutboxReconciliationReport> {
                reconciler.reconcileOnce(NOW)
            }
            assertTrue(preparationEntered.await(2, TimeUnit.SECONDS))
            val direct = executor.submit<AndroidPlatformStateAuthority> {
                repository.commit(competing)
            }

            assertEquals(competingVersion, direct.get(2, TimeUnit.SECONDS).hostStateVersion)
            releasePreparation.countDown()

            val report = atomic.get(2, TimeUnit.SECONDS)
            assertFalse(report.aborted)
            assertEquals(2, store.commitAttempts)
            assertEquals(2, store.successfulCommits)
            assertEquals(
                competingVersion.generation + 1,
                store.current.hostStateVersion.generation,
            )
            assertEquals(
                AndroidHostCommandEffectState.Succeeded,
                store.current.effect(fixture.claim.effectID).state,
            )
        } finally {
            releasePreparation.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `CAS rebase budget exhaustion aborts without guessing or scheduling`() {
        val fixture = addUnknown(baseline(), index = 1)
        val store = FakeStore(fixture.authority, commitMode = CommitMode.AlwaysConflict)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val report = reconciler(
            store = store,
            observer = outcomeObserver(AndroidHostCommandEffectProofOutcome.NotApplied),
            scheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler(scheduled::add),
            limits = AndroidPlatformOutboxReconcilerLimits(maxCasRebasesPerEffect = 0),
        ).reconcileOnce(NOW)

        assertTrue(report.aborted)
        assertEquals(1, report.authoritySnapshotCount)
        assertEquals(1, store.commitAttempts)
        assertTrue(scheduled.isEmpty())
        assertEquals(
            listOf(
                AndroidPlatformOutboxReconciliationDisposition.CasConflictRebased,
                AndroidPlatformOutboxReconciliationDisposition.CasConflictExhausted,
            ),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
    }

    @Test
    fun `applied write uncertainty reloads exact Authority before publishing Ready wake`() {
        val fixture = addUnknown(baseline(), index = 1)
        val store = FakeStore(fixture.authority, commitMode = CommitMode.UncertainApplied)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val report = reconciler(
            store = store,
            observer = outcomeObserver(AndroidHostCommandEffectProofOutcome.NotApplied),
            scheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler { ticket ->
                assertEquals(
                    AndroidHostCommandEffectState.Ready,
                    store.current.effect(ticket.effectID).state,
                )
                scheduled += ticket
            },
        ).reconcileOnce(NOW)

        assertFalse(report.aborted)
        assertEquals(2, store.loads)
        assertEquals(1, store.commitAttempts)
        assertEquals(1, scheduled.size)
        assertEquals(
            AndroidHostCommandEffectState.Ready,
            store.current.effect(fixture.claim.effectID).state,
        )
    }

    @Test
    fun `unreconciled persistence uncertainty aborts and never publishes wake`() {
        val fixture = addUnknown(baseline(), index = 1)
        val store = FakeStore(fixture.authority, commitMode = CommitMode.UncertainUnreadable)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val report = reconciler(
            store = store,
            observer = outcomeObserver(AndroidHostCommandEffectProofOutcome.NotApplied),
            scheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler(scheduled::add),
        ).reconcileOnce(NOW)

        assertTrue(report.aborted)
        assertTrue(scheduled.isEmpty())
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.PersistenceUncertain),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
        assertEquals(
            AndroidHostCommandEffectState.Unknown,
            store.current.effect(fixture.claim.effectID).state,
        )
    }

    private fun reconciler(
        store: FakeStore,
        observer: AndroidPlatformOutboxSideEffectObservationPort,
        resolver: AndroidPlatformOutboxAuthoritativeResolver = PolicyResolver(),
        scheduler: AndroidPlatformOutboxReconciliationPostCommitScheduler =
            AndroidPlatformOutboxReconciliationPostCommitScheduler { },
        claimSupersessionPolicy: AndroidPlatformOutboxClaimSupersessionPolicy =
            AndroidPlatformNoOutboxClaimSupersessionPolicy,
        postCommitLifecycleScan: () -> Boolean = { false },
        limits: AndroidPlatformOutboxReconcilerLimits = AndroidPlatformOutboxReconcilerLimits(),
    ) = AndroidPlatformDurableOutboxReconciler(
        repository = AndroidPlatformStateRepository(store),
        observer = observer,
        resolver = resolver,
        postCommitScheduler = scheduler,
        postCommitLifecycleScan = postCommitLifecycleScan,
        claimSupersessionPolicy = claimSupersessionPolicy,
        limits = limits,
    )

    private fun outcomeObserver(
        outcome: AndroidHostCommandEffectProofOutcome,
    ) = AndroidPlatformOutboxSideEffectObservationPort { request ->
        proof(request.effect, outcome, "outcome-${outcome.wireValue}")
    }

    private fun claimedNativeStart(
        processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        leaseUntilUnixMs: Long,
    ): NativeFixture {
        val desired = nativeDesired()
        val initial = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = VERSION,
                tunnelSession = null,
                corruptTunnelSnapshot = null,
                preferences = AndroidPlatformPreferences("zh-CN", true, 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 1,
            ),
        )
        val command = nativeStartCommand()
        val reserved = (
            AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
                current = initial,
                command = command,
                prepareEffectID = NATIVE_PREPARE_EFFECT_ID,
                nowUnixMs = NOW - 20,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val prepareCandidate = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved.host,
            effectID = NATIVE_PREPARE_EFFECT_ID,
            leaseOwner = "native-fixture-prepare",
            leaseUntilUnixMs = NOW + 100,
            nowUnixMs = NOW - 19,
        )
        val prepareClaim = requireNotNull(prepareCandidate.claim)
        val preparedAuthority = reserved.copy(host = prepareCandidate.next)
        val prepareProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                prepareClaim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = prepareClaim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = NOW - 18,
            desiredArtifact = desired.descriptor,
            externalWitnessID = "core:native-fixture-prepared",
        )
        val dispatched = (
            AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(
                current = preparedAuthority,
                prepareProof = prepareProof,
                desired = desired,
                permissionRoute =
                    AndroidPlatformStartPermissionRoute.AlreadyGranted(NATIVE_START_EFFECT_ID),
                nowUnixMs = NOW - 17,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = dispatched.host,
            effectID = NATIVE_START_EFFECT_ID,
            leaseOwner = processEpoch.leaseOwner(),
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = NOW - 16,
        )
        return NativeFixture(
            authority = dispatched.copy(host = claimed.next),
            claim = requireNotNull(claimed.claim),
            artifacts = mapOf(desired.descriptor.content to desired.config.toByteArray()),
        )
    }

    private fun nativeDesired(): AndroidPlatformTunnelSessionMaterialization {
        val config = "{}"
        val bytes = config.toByteArray()
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = NATIVE_DESIRED_CURSOR,
            descriptor = AndroidTunnelArtifactDescriptor(
                content = AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
                provenance = AndroidTunnelArtifactProvenance(
                    AndroidCoreStateVersion("s1:${"9".repeat(32)}", 1),
                    smartRouting = true,
                ),
            ),
            config = config,
            profileID = "native-reconciler-profile",
            clashPort = 39_100,
        )
    }

    private fun nativeStartCommand(): AndroidHostCommandRecord {
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"a".repeat(32)}",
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

    private fun nativeStopCommand(): AndroidHostCommandRecord {
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 900}:${NOW + 60_000}:${"b".repeat(32)}",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray())}",
            createdUnixMs = NOW - 900,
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
            targetSession = NATIVE_DESIRED_CURSOR,
        )
    }

    private fun supersedingRuntimeFence(
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformNativeRuntimeCommitFence {
        val witness = "native-ledger:superseded-process"
        return AndroidPlatformNativeRuntimeCommitFence(
            receiptKey = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
                claim = claim,
                processEpoch = OLD_EPOCH,
                serviceGeneration = 1,
            ),
            receiptPhase = AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
            receiptRecordedUnixMs = NOW - 1,
            processEpoch = CURRENT_EPOCH,
            serviceGeneration = null,
            runtimeLifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
            resourceRevision = 4,
            runtimeUpdatedUnixMs = NOW,
            externalWitnessID = witness,
        )
    }

    private fun runtimeLostProof(
        effect: AndroidHostCommandEffect,
        fence: AndroidPlatformNativeRuntimeCommitFence,
    ): AndroidHostCommandEffectProof {
        val claim = effect.claim()
        return AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.RuntimeLost,
            ),
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.RuntimeLost,
            observedUnixMs = NOW,
            externalWitnessID = fence.externalWitnessID,
            detail = "native owner ended with the superseded process epoch",
            nativeRuntimeFence = fence,
        )
    }

    private fun baseline(): AndroidPlatformStateAuthority =
        AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = VERSION,
                tunnelSession = null,
                corruptTunnelSnapshot = null,
                preferences = AndroidPlatformPreferences("zh-CN", true, 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 1,
            ),
        )

    private fun addClaimed(
        authority: AndroidPlatformStateAuthority,
        index: Int,
        leaseUntilUnixMs: Long,
        createdUnixMs: Long = NOW - 10_000 + index,
    ): Fixture {
        val ref = commandRef(index, createdUnixMs)
        val effectID = "e1:${index.toString(16).padStart(32, '0')}"
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = createdUnixMs,
            updatedUnixMs = createdUnixMs,
            terminalUnixMs = null,
        )
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = authority.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = effectID,
                kind = AndroidHostCommandEffectKind.PublishNotification,
            ),
            nowUnixMs = createdUnixMs + 10,
        )
        val reservedAuthority = authority.copy(host = reserved.next)
        val claimTime = minOf(leaseUntilUnixMs - 1, NOW - 1_000)
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reservedAuthority.host,
            effectID = effectID,
            leaseOwner = "reconciler-test-$index",
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = claimTime,
        )
        return Fixture(
            authority = reservedAuthority.copy(host = claimed.next),
            claim = requireNotNull(claimed.claim),
        )
    }

    private fun addUnknown(
        authority: AndroidPlatformStateAuthority,
        index: Int,
        createdUnixMs: Long = NOW - 10_000 + index,
    ): Fixture {
        val claimed = addClaimed(
            authority = authority,
            index = index,
            leaseUntilUnixMs = NOW - 500,
            createdUnixMs = createdUnixMs,
        )
        val effect = claimed.authority.effect(claimed.claim.effectID)
        val expired = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            aggregate = claimed.authority.host,
            effectID = effect.effectID,
            proof = proof(
                effect = effect,
                outcome = AndroidHostCommandEffectProofOutcome.Unknown,
                proofSuffix = "fixture-$index",
                observedUnixMs = NOW - 400,
            ),
            nowUnixMs = NOW - 400,
        )
        return claimed.copy(authority = claimed.authority.copy(host = expired.next))
    }

    private fun proof(
        effect: AndroidHostCommandEffect,
        outcome: AndroidHostCommandEffectProofOutcome,
        proofSuffix: String,
        observedUnixMs: Long = NOW,
    ): AndroidHostCommandEffectProof = AndroidHostCommandEffectProof(
        proofID = "p1:${sha256("$proofSuffix:${effect.effectID}".toByteArray()).take(32)}",
        claim = effect.claim(),
        outcome = outcome,
        observedUnixMs = observedUnixMs,
        externalWitnessID = "witness:$proofSuffix",
        detail = when (outcome) {
            AndroidHostCommandEffectProofOutcome.Unknown -> "authoritative outcome remains unknown"
            AndroidHostCommandEffectProofOutcome.FailedTerminal -> "authoritative terminal failure"
            else -> null
        },
    )

    private fun AndroidHostCommandEffect.claim(): AndroidHostCommandEffectClaim =
        AndroidHostCommandEffectClaim(
            effectID = effectID,
            ordinal = ordinal,
            commandRef = commandRef,
            kind = kind,
            attempt = attempt,
            leaseOwner = requireNotNull(leaseOwner),
            leaseUntilUnixMs = requireNotNull(leaseUntilUnixMs),
            targetSession = targetSession,
            desiredSession = desiredSession,
            desiredArtifact = desiredArtifact,
            appliedArtifact = appliedArtifact,
            cleanupTarget = cleanupTarget,
        )

    private fun commandRef(index: Int, createdUnixMs: Long): AndroidHostCommandRef =
        AndroidHostCommandRef(
            logicalID = "m1:$createdUnixMs:${NOW + 120_000}:${index.toString(16).padStart(32, '0')}",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = "sha256:${sha256("{}".toByteArray())}",
            createdUnixMs = createdUnixMs,
            expiresUnixMs = NOW + 120_000,
        )

    private fun AndroidPlatformStateAuthority.effect(
        effectID: String,
    ): AndroidHostCommandEffect = host.effectHistories.values
        .flatten()
        .single { it.effectID == effectID }

    private data class Fixture(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private data class NativeFixture(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
        val artifacts: Map<AndroidTunnelArtifactContentIdentity, ByteArray>,
    )

    private data class Observed(
        val effectID: String,
        val state: AndroidHostCommandEffectState,
        val reason: AndroidPlatformOutboxObservationReason,
    )

    private class PolicyResolver(
        private val includeReadyTicket: Boolean = false,
    ) : AndroidPlatformOutboxAuthoritativeResolver {
        var expiryCalls = 0
            private set
        var resolutionCalls = 0
            private set

        override fun projectExpiredClaim(
            request: AndroidPlatformOutboxExpiredClaimProjectionRequest,
        ): AndroidPlatformStateAuthority {
            expiryCalls += 1
            return request.current.copy(host = request.hostCandidate.next)
        }

        override fun resolveUnknown(
            request: AndroidPlatformOutboxResolutionRequest,
        ): AndroidPlatformStateAuthorityTransition {
            resolutionCalls += 1
            val candidate = AndroidHostDurableAggregatePolicy.resolveUnknownEffect(
                aggregate = request.current.host,
                effectID = request.effect.effectID,
                proof = request.proof,
                nowUnixMs = request.nowUnixMs,
            )
            val next = request.current.copy(host = candidate.next)
            val transaction = AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = candidate.expectedVersion,
                expectedArtifactFence = candidate.expectedArtifactFence,
                authority = next,
            )
            val ticket = if (
                includeReadyTicket &&
                request.proof.outcome == AndroidHostCommandEffectProofOutcome.NotApplied
            ) {
                AndroidPlatformStatePostCommitWorkTicket(
                    committedHostStateVersion = next.hostStateVersion,
                    commandRef = request.effect.commandRef,
                    effectID = request.effect.effectID,
                    kind = request.effect.kind,
                )
            } else {
                null
            }
            return AndroidPlatformStateAuthorityTransition.Commit(transaction, ticket)
        }

        override fun resolveSupersededProcessClaim(
            request: AndroidPlatformOutboxResolutionRequest,
        ): AndroidPlatformStateAuthorityTransition =
            error("generic PolicyResolver has no superseded native fixture")
    }

    private enum class CommitMode {
        Normal,
        ConflictOnce,
        AlwaysConflict,
        UncertainApplied,
        UncertainUnreadable,
    }

    private class FakeStore(
        initial: AndroidPlatformStateAuthority,
        private val commitMode: CommitMode = CommitMode.Normal,
        private val artifacts: Map<AndroidTunnelArtifactContentIdentity, ByteArray> = emptyMap(),
    ) : AndroidPlatformStateStore {
        var current = initial
            private set
        var loads = 0
            private set
        var commitAttempts = 0
            private set
        var successfulCommits = 0
            private set
        val commitCandidates = mutableListOf<AndroidPlatformStateAuthorityCommit>()
        var commitEnteredAction: (() -> Unit)? = null
        private var conflictInjected = false
        private var failNextLoad = false

        override fun load(): AndroidPlatformStateAuthority {
            loads += 1
            if (failNextLoad) {
                failNextLoad = false
                throw IOException("injected reconciliation reload failure")
            }
            return current
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult =
            AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            commitEnteredAction?.invoke()
            commitAttempts += 1
            commitCandidates += candidate
            if (commitMode == CommitMode.AlwaysConflict) {
                return AndroidPlatformStateCommitResult.Conflict(current.hostStateVersion)
            }
            if (commitMode == CommitMode.ConflictOnce && !conflictInjected) {
                conflictInjected = true
                val nextVersion = AndroidHostStateVersion(
                    current.hostStateVersion.lineage,
                    current.hostStateVersion.generation + 1,
                )
                current = current.copy(host = current.host.copy(version = nextVersion))
                return AndroidPlatformStateCommitResult.Conflict(current.hostStateVersion)
            }
            if (
                candidate.expectedHostStateVersion != current.hostStateVersion ||
                candidate.expectedArtifactFence != AndroidTunnelArtifactLifecycle.ownerFence(
                    current.host.artifactLifecycle,
                )
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.hostStateVersion)
            }
            when (commitMode) {
                CommitMode.UncertainApplied -> {
                    current = candidate.authority
                    throw uncertainty()
                }
                CommitMode.UncertainUnreadable -> {
                    failNextLoad = true
                    throw uncertainty()
                }
                CommitMode.Normal,
                CommitMode.ConflictOnce,
                CommitMode.AlwaysConflict,
                -> Unit
            }
            current = candidate.authority
            successfulCommits += 1
            return AndroidPlatformStateCommitResult.Committed(current.hostStateVersion)
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? =
            artifacts[identity]?.copyOf()

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult =
            AndroidPlatformPermissionResultCommitResult.Conflict(current.hostStateVersion)

        override fun close() = Unit

        private fun uncertainty() = AndroidPlatformStateStoreWriteUncertainException(
            "injected write uncertainty",
            IOException("commit acknowledgement lost"),
        )
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)
        val OLD_EPOCH = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"4".repeat(64)}")
        val CURRENT_EPOCH = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"5".repeat(64)}")
        const val NATIVE_PREPARE_EFFECT_ID = "e1:66666666666666666666666666666666"
        const val NATIVE_START_EFFECT_ID = "e1:77777777777777777777777777777777"
        const val NATIVE_STOP_EFFECT_ID = "e1:99999999999999999999999999999999"
        val NATIVE_DESIRED_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("8".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 100,
        )

        fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
            .digest(bytes)
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
    }
}

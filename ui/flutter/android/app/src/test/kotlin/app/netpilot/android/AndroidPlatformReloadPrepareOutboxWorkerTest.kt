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

class AndroidPlatformReloadPrepareOutboxWorkerTest {
    @Test
    fun `Core runtime reload may change effective routing while legacy preferences stay unchanged`() {
        val scenario = claimedCoreRuntimeReload()
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val scheduler = RecordingScheduler(events)
        val worker = worker(
            store = store,
            events = events,
            scheduler = scheduler,
            nativeTopology = exactNativeRuntimeTopologyPort {
                AndroidTunnelArtifactOwner(APPLIED_CURSOR, appliedDescriptor())
            },
        ) {
            desiredArtifact().copy(effectiveSmartRouting = true)
        }

        val result = worker.execute(scenario.claim, NOW + 2)
            as AndroidPlatformReloadPrepareWorkerResult.Committed

        assertEquals(listOf("core", "commit", "schedule"), events)
        assertEquals(AndroidPlatformPreferences("zh-CN", false, 3), result.authority.preferences)
        assertEquals(true, result.authority.tunnelSession?.smartRouting)
        assertEquals(CORE_DESIRED, result.authority.tunnelSession?.configCoreStateVersion)
        val successor = result.authority.effect(scenario.reloadEffectID)
        assertEquals(AndroidHostCommandEffectKind.ReloadNativeTunnel, successor.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, successor.state)
        assertEquals(true, successor.desiredArtifact?.smartRouting)
        assertEquals(false, successor.appliedArtifact?.smartRouting)
    }

    @Test
    fun `preferences-only reload with one Core version keeps exact old and desired artifacts`() {
        val scenario = claimedReload()
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val worker = worker(store, events, RecordingScheduler(events)) {
            desiredArtifact().copy(sourceStateVersion = CORE_APPLIED)
        }

        val result = worker.execute(scenario.claim, NOW + 2)
            as AndroidPlatformReloadPrepareWorkerResult.Committed
        val runtime = requireNotNull(result.authority.tunnelSession).runtimeApply

        assertEquals(AndroidRuntimeApplyState.Pending, runtime.state)
        assertEquals(CORE_APPLIED, runtime.targetCoreStateVersion)
        assertEquals(CORE_APPLIED, runtime.appliedCoreStateVersion)
        assertEquals(
            result.authority,
            AndroidPlatformStateAuthoritySqlRowCodec.decode(
                AndroidPlatformStateAuthoritySqlRowCodec.encode(result.authority),
            ),
        )

        val provider = AndroidRepositoryControlV1PlatformStateReadProviders(
            repository = AndroidPlatformStateRepository(store),
            runtimeTunnelStatus = { tunnelRuntimeFixture() },
            nativeRuntimeConfirmed = { true },
        )
        val status = AndroidControlV1ReadMapper.tunnelStatus(provider.tunnelStatus())
        assertEquals(
            app.netpilot.contract.v1.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING,
            status.lifecycle.artifactApply.state,
        )
        assertEquals(
            CORE_APPLIED.toProto(),
            status.lifecycle.artifactApply.targetCoreStateVersion,
        )
        assertEquals(
            CORE_APPLIED.toProto(),
            status.lifecycle.artifactApply.appliedCoreStateVersion,
        )
        assertEquals(
            sha256(DESIRED_CONFIG.toByteArray()),
            status.lifecycle.artifactApply.desiredArtifact.configSha256,
        )
        assertEquals(
            sha256(APPLIED_CONFIG.toByteArray()),
            status.lifecycle.artifactApply.appliedArtifact.configSha256,
        )
        assertTrue(
            status.lifecycle.artifactApply.desiredArtifact.configSha256 !=
                status.lifecycle.artifactApply.appliedArtifact.configSha256,
        )
    }

    @Test
    fun `exact claim binds applied owner Core request full Authority CAS and native wake`() {
        val scenario = claimedReload()
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val scheduler = RecordingScheduler(events)
        val requests = mutableListOf<AndroidTunnelArtifactRequest>()
        val worker = worker(store, events, scheduler) { request ->
            requests += request
            desiredArtifact()
        }

        val result = worker.execute(scenario.claim, NOW + 2)
            as AndroidPlatformReloadPrepareWorkerResult.Committed

        assertEquals(listOf("core", "commit", "schedule"), events)
        assertEquals(
            listOf(
                AndroidTunnelArtifactRequest(
                    profileID = PROFILE_ID,
                    minimumStateVersion = CORE_APPLIED,
                    smartRouting = true,
                    clashPort = CLASH_PORT,
                    controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET,
                ),
            ),
            requests,
        )
        assertEquals(version(4), result.authority.host.version)
        assertEquals(AndroidPlatformPreferences("zh-CN", true, 4), result.authority.preferences)
        assertEquals(DESIRED_CURSOR, result.authority.tunnelSession?.cursor())
        assertEquals(DESIRED_CONFIG, result.authority.tunnelSession?.config)
        assertEquals(CORE_DESIRED, result.authority.tunnelSession?.configCoreStateVersion)
        assertEquals(AndroidRuntimeApplyState.Pending, result.authority.tunnelSession?.runtimeApply?.state)
        assertEquals(
            AndroidHostCommandEffectState.Succeeded,
            result.authority.effect(scenario.prepareEffectID).state,
        )
        val successor = result.authority.effect(scenario.reloadEffectID)
        assertEquals(AndroidHostCommandEffectKind.ReloadNativeTunnel, successor.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, successor.state)
        assertEquals(APPLIED_CURSOR, successor.targetSession)
        assertEquals(DESIRED_CURSOR, successor.desiredSession)
        assertEquals(desiredDescriptor(), successor.desiredArtifact)
        assertEquals(appliedDescriptor(), successor.appliedArtifact)
        assertEquals(1, store.lastArtifactWrites.size)
        assertArrayEquals(
            DESIRED_CONFIG.toByteArray(StandardCharsets.UTF_8),
            store.lastArtifactWrites.single().bytes(),
        )
        assertEquals(
            AndroidPlatformStatePostCommitWorkTicket(
                committedHostStateVersion = version(4),
                commandRef = scenario.claim.commandRef,
                effectID = scenario.reloadEffectID,
                kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
            ),
            scheduler.tickets.single(),
        )
    }

    @Test
    fun `terminal Core rejection closes command while active owner preferences and lifecycle remain exact`() {
        val scenario = claimedReload()
        val before = scenario.authority
        val events = mutableListOf<String>()
        val store = FakeStore(before, events)
        val scheduler = RecordingScheduler(events)
        val worker = worker(store, events, scheduler) {
            throw AndroidTunnelArtifactRejectedException("profile snapshot cannot compile")
        }

        val result = worker.execute(scenario.claim, NOW + 2)
            as AndroidPlatformReloadPrepareWorkerResult.TerminalRejected

        assertEquals(listOf("core", "commit"), events)
        assertEquals(before.tunnelSession, result.authority.tunnelSession)
        assertEquals(before.preferences, result.authority.preferences)
        assertEquals(before.host.artifactLifecycle, result.authority.host.artifactLifecycle)
        assertEquals(AndroidTunnelSessionPhase.Active, result.authority.host.tunnelPhase)
        assertNull(result.authority.host.lifecycleOwnership.executionOwner)
        assertNull(result.authority.host.lifecycleOwnership.reservedStop)
        assertEquals(AndroidHostCommandState.RejectedTerminal, result.authority.command().state)
        assertEquals(
            AndroidHostCommandErrorCode.FailedPrecondition,
            result.authority.command().error?.code,
        )
        assertEquals(
            AndroidHostCommandEffectState.FailedTerminal,
            result.authority.effect(scenario.prepareEffectID).state,
        )
        assertEquals(
            AndroidPlatformHostCommandIdentityPolicy.proofID(
                scenario.claim,
                AndroidHostCommandEffectProofOutcome.FailedTerminal,
            ),
            result.authority.effect(scenario.prepareEffectID).lastProof?.proofID,
        )
        assertTrue(store.lastArtifactWrites.isEmpty())
        assertTrue(scheduler.tickets.isEmpty())
    }

    @Test
    fun `terminal rejection transition is an exact replay and never mutates the active projection`() {
        val scenario = claimedReload(nonce = "2")
        val detail = "Core rejected deterministic projection"
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                scenario.claim,
                AndroidHostCommandEffectProofOutcome.FailedTerminal,
            ),
            claim = scenario.claim,
            outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            observedUnixMs = NOW + 2,
            externalWitnessID = "core:reload-artifact-rejected",
            detail = detail,
        )
        val error = AndroidHostCommandError(
            AndroidHostCommandErrorCode.FailedPrecondition,
            detail,
            retryable = false,
        )

        val commit = AndroidPlatformReloadAuthorityTransitionPolicy.rejectPreparation(
            current = scenario.authority,
            prepareProof = proof,
            applied = appliedMaterialization(),
            commandFence = scenario.authority.command(),
            error = error,
            nowUnixMs = NOW + 2,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val settled = commit.transaction.authority

        assertEquals(scenario.authority.tunnelSession, settled.tunnelSession)
        assertEquals(scenario.authority.preferences, settled.preferences)
        assertEquals(scenario.authority.host.artifactLifecycle, settled.host.artifactLifecycle)
        assertTrue(commit.transaction.artifactWrites.isEmpty())
        assertNull(commit.postCommitWork)
        val replay = AndroidPlatformReloadAuthorityTransitionPolicy.rejectPreparation(
            current = settled,
            prepareProof = proof,
            applied = appliedMaterialization(),
            commandFence = scenario.authority.command(),
            error = error,
            nowUnixMs = NOW + 20,
        ) as AndroidPlatformStateAuthorityTransition.Replay
        assertSame(settled, replay.authority)
    }

    @Test
    fun `invalid Core profile hash StateVersion and UTF8 proofs are terminal and never wake native`() {
        val invalid = listOf<(AndroidTunnelArtifactRequest) -> AndroidPreparedTunnelArtifact>(
            { desiredArtifact().copy(profileID = "another-profile") },
            { desiredArtifact().copy(configHash = "0".repeat(64)) },
            {
                desiredArtifact().copy(
                    sourceStateVersion = AndroidCoreStateVersion(
                        "s1:${"e".repeat(32)}",
                        CORE_APPLIED.generation + 1,
                    ),
                )
            },
            {
                val malformed = "bad-\uD800-config"
                desiredArtifact().copy(
                    config = malformed,
                    configHash = sha256(malformed.toByteArray(StandardCharsets.UTF_8)),
                )
            },
        )
        invalid.forEachIndexed { index, prepare ->
            val scenario = claimedReload(nonce = (index + 2).toString())
            val events = mutableListOf<String>()
            val store = FakeStore(scenario.authority, events)
            val scheduler = RecordingScheduler(events)

            val result = worker(store, events, scheduler, prepare = prepare)
                .execute(scenario.claim, NOW + 2)
                as AndroidPlatformReloadPrepareWorkerResult.TerminalRejected

            assertEquals("case $index", listOf("core", "commit"), events)
            assertEquals(
                "case $index",
                AndroidHostCommandState.RejectedTerminal,
                result.authority.command().state,
            )
            assertEquals("case $index", scenario.authority.tunnelSession, result.authority.tunnelSession)
            assertTrue("case $index", scheduler.tickets.isEmpty())
        }
    }

    @Test
    fun `retryable Core failure preserves the exact claim and performs no Store write`() {
        val scenario = claimedReload()
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val failure = AndroidTunnelArtifactRetryableException("Core is temporarily unavailable")
        val worker = worker(store, events, RecordingScheduler(events)) { throw failure }

        assertSame(
            failure,
            assertThrows(AndroidTunnelArtifactRetryableException::class.java) {
                worker.execute(scenario.claim, NOW + 2)
            },
        )
        assertEquals(listOf("core"), events)
        assertEquals(0, store.commitCount)
        assertEquals(scenario.authority, store.current)
        assertEquals(
            AndroidHostCommandEffectState.Claimed,
            store.current.effect(scenario.prepareEffectID).state,
        )
    }

    @Test
    fun `expired and rebound claims fail before the Core boundary`() {
        val expired = claimedReload(nonce = "6")
        val expiredEvents = mutableListOf<String>()
        val expiredStore = FakeStore(expired.authority, expiredEvents)
        assertThrows(AndroidPlatformReloadPrepareWorkerException::class.java) {
            worker(expiredStore, expiredEvents, RecordingScheduler(expiredEvents))
                .execute(expired.claim, expired.claim.leaseUntilUnixMs)
        }
        assertTrue(expiredEvents.isEmpty())

        val rebound = claimedReload(nonce = "7")
        val reboundEvents = mutableListOf<String>()
        val reboundStore = FakeStore(rebound.authority, reboundEvents)
        assertThrows(AndroidPlatformReloadPrepareWorkerException::class.java) {
            worker(reboundStore, reboundEvents, RecordingScheduler(reboundEvents))
                .execute(rebound.claim.copy(attempt = rebound.claim.attempt + 1), NOW + 2)
        }
        assertTrue(reboundEvents.isEmpty())
    }

    @Test
    fun `applied claim descriptor must match the Authority owner before Core is called`() {
        val scenario = claimedReload(nonce = "1")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val rebound = scenario.claim.copy(appliedArtifact = desiredDescriptor())

        assertThrows(AndroidPlatformReloadPrepareWorkerException::class.java) {
            worker(store, events, RecordingScheduler(events))
                .execute(rebound, NOW + 2)
        }

        assertTrue(events.isEmpty())
        assertEquals(0, store.commitCount)
    }

    @Test
    fun `invalid canonical payload terminalizes before Core and preserves the applied owner`() {
        val invalidPayload = "{" +
            "\"expected_host_state_version\":{" +
            "\"generation\":1,\"lineage\":\"$HOST_LINEAGE\"}," +
            "\"expected_preferences_generation\":3," +
            "\"smart_routing\":true}"
        val scenario = claimedReload(payload = invalidPayload, nonce = "9")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)

        val result = worker(store, events, RecordingScheduler(events))
            .execute(scenario.claim, NOW + 2)
            as AndroidPlatformReloadPrepareWorkerResult.TerminalRejected

        assertEquals(listOf("commit"), events)
        assertEquals(AndroidHostCommandErrorCode.InvalidArgument, result.authority.command().error?.code)
        assertEquals(scenario.authority.tunnelSession, result.authority.tunnelSession)
    }

    @Test
    fun `scheduler crash after commit is recovered by late claim replay without rerunning Core`() {
        val scenario = claimedReload(nonce = "a")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val scheduler = RecordingScheduler(events, failuresRemaining = 1)
        var coreCalls = 0
        val worker = worker(store, events, scheduler) {
            coreCalls += 1
            desiredArtifact()
        }

        assertThrows(IllegalStateException::class.java) {
            worker.execute(scenario.claim, NOW + 2)
        }
        val commitsAfterFirst = store.commitCount
        val replay = worker.execute(scenario.claim, NOW + 3)
            as AndroidPlatformReloadPrepareWorkerResult.Replayed

        assertTrue(replay.rewokeReadySuccessor)
        assertEquals(1, coreCalls)
        assertEquals(commitsAfterFirst, store.commitCount)
        assertEquals(1, scheduler.tickets.size)
        assertEquals(scenario.reloadEffectID, scheduler.tickets.single().effectID)
    }

    @Test
    fun `terminal rejection late replay performs no Core call Store write or wake`() {
        val scenario = claimedReload(nonce = "b")
        val firstEvents = mutableListOf<String>()
        val store = FakeStore(scenario.authority, firstEvents)
        val first = worker(store, firstEvents, RecordingScheduler(firstEvents)) {
            throw AndroidTunnelArtifactRejectedException("terminal")
        }
        first.execute(scenario.claim, NOW + 2)
        val commitCount = store.commitCount
        val replayEvents = mutableListOf<String>()
        val replay = worker(store, replayEvents, RecordingScheduler(replayEvents)) {
            throw AssertionError("Core must not run during terminal replay")
        }.execute(scenario.claim, NOW + 3)

        assertTrue(replay is AndroidPlatformReloadPrepareWorkerResult.TerminalRejected)
        assertEquals(commitCount, store.commitCount)
        assertTrue(replayEvents.isEmpty())
    }

    @Test
    fun `CAS race after pure Core projection fails closed and never wakes native`() {
        val scenario = claimedReload(nonce = "c")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events).apply {
            commitMode = CommitMode.Conflict
        }
        val scheduler = RecordingScheduler(events)

        assertThrows(AndroidPlatformStateConflictException::class.java) {
            worker(store, events, scheduler).execute(scenario.claim, NOW + 2)
        }

        assertEquals(listOf("core", "commit"), events)
        assertEquals(scenario.authority, store.current)
        assertTrue(scheduler.tickets.isEmpty())
    }

    @Test
    fun `write uncertainty wakes only after exact durable reconciliation`() {
        val scenario = claimedReload(nonce = "d")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events).apply {
            commitMode = CommitMode.UncertainExact
        }
        val scheduler = RecordingScheduler(events)

        val result = worker(store, events, scheduler).execute(scenario.claim, NOW + 2)
            as AndroidPlatformReloadPrepareWorkerResult.Committed

        assertEquals(listOf("core", "commit", "schedule"), events)
        assertEquals(version(4), result.authority.host.version)
        assertEquals(1, scheduler.tickets.size)
    }

    @Test
    fun `write uncertainty with a different durable winner fails closed without wake`() {
        val scenario = claimedReload(nonce = "e")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events).apply {
            commitMode = CommitMode.UncertainDifferent
        }
        val scheduler = RecordingScheduler(events)

        val conflict = assertThrows(AndroidPlatformStateConflictException::class.java) {
            worker(store, events, scheduler).execute(scenario.claim, NOW + 2)
        }

        assertTrue(conflict.cause is AndroidPlatformStateStoreWriteUncertainException)
        assertEquals(listOf("core", "commit"), events)
        assertTrue(scheduler.tickets.isEmpty())
        assertEquals(1L, store.current.dedupeFloorUnixMs)
    }

    @Test
    fun `concurrent language-only generation advance is retained by admitted Reload continuation`() {
        val scenario = claimedReload(nonce = "f")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val repository = AndroidPlatformStateRepository(store)
        val scheduler = RecordingScheduler(events)
        val expiry = RecordingExpiryWake(events, onArm = {
            val current = repository.snapshotAuthority()
            repository.commit(
                AndroidPlatformStateAuthorityCommit(
                    expectedHostStateVersion = current.host.version,
                    expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                        current.host.artifactLifecycle,
                    ),
                    authority = current.copy(
                        host = current.host.copy(version = version(4)),
                        preferences = AndroidPlatformPreferences("en-US", false, 4),
                    ),
                    artifactWrites = emptyList(),
                ),
            )
        })

        val result = worker(
            store = store,
            events = events,
            scheduler = scheduler,
            expiryWakeScheduler = expiry,
            repository = repository,
            prepare = {
                desiredArtifact().copy(validUntilUnixSeconds = VALID_UNTIL_SECONDS)
            },
        )
            .execute(scenario.claim, NOW + 2)
            as AndroidPlatformReloadPrepareWorkerResult.Committed

        assertEquals(listOf("core", "expiry", "commit", "commit", "schedule"), events)
        assertEquals(2, store.commitCount)
        assertEquals(AndroidPlatformPreferences("en-US", true, 5), result.authority.preferences)
    }

    @Test
    fun `decision-cache deadline is durably armed before Reload Authority commit`() {
        val scenario = claimedReload(nonce = "1")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val expiry = RecordingExpiryWake(events)

        worker(
            store = store,
            events = events,
            scheduler = RecordingScheduler(events),
            prepare = { desiredArtifact().copy(validUntilUnixSeconds = VALID_UNTIL_SECONDS) },
            expiryWakeScheduler = expiry,
        ).execute(scenario.claim, NOW + 2)

        assertEquals(listOf("core", "expiry", "commit", "schedule"), events)
        assertEquals(
            AndroidPlatformDecisionCacheExpiryWakeArmRequest(
                PROFILE_ID,
                CORE_DESIRED,
                AndroidPlatformDecisionCacheExpiryWakeProvenance.Session(DESIRED_CURSOR),
                VALID_UNTIL_SECONDS * 1_000L,
            ),
            expiry.requests.single(),
        )

        val failed = claimedReload(nonce = "2")
        val failedEvents = mutableListOf<String>()
        val failedStore = FakeStore(failed.authority, failedEvents)
        assertThrows(AndroidPlatformReloadPrepareWorkerRetryableException::class.java) {
            worker(
                store = failedStore,
                events = failedEvents,
                scheduler = RecordingScheduler(failedEvents),
                prepare = { desiredArtifact().copy(validUntilUnixSeconds = VALID_UNTIL_SECONDS) },
                expiryWakeScheduler = RecordingExpiryWake(failedEvents, fail = true),
            ).execute(failed.claim, NOW + 2)
        }
        assertEquals(listOf("core", "expiry"), failedEvents)
        assertEquals(0, failedStore.commitCount)
        assertEquals(
            AndroidHostCommandEffectState.Claimed,
            failedStore.current.effect(failed.prepareEffectID).state,
        )
    }

    @Test
    fun `frozen Reload result replays a terminal winner committed during expiry arm`() {
        val scenario = claimedReload(nonce = "3")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val repository = AndroidPlatformStateRepository(store)
        val scheduler = RecordingScheduler(events)
        val expiry = RecordingExpiryWake(events, onArm = {
            val current = repository.snapshotAuthority()
            val detail = "competing terminal Reload preparation result"
            val proof = AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                    scenario.claim,
                    AndroidHostCommandEffectProofOutcome.FailedTerminal,
                ),
                claim = scenario.claim,
                outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
                observedUnixMs = NOW + 2,
                externalWitnessID = "core:test:terminal-reload-winner",
                detail = detail,
            )
            val transition = AndroidPlatformReloadAuthorityTransitionPolicy.rejectPreparation(
                current = current,
                prepareProof = proof,
                applied = appliedMaterialization(),
                commandFence = current.command(),
                error = AndroidHostCommandError(
                    AndroidHostCommandErrorCode.FailedPrecondition,
                    detail,
                    retryable = false,
                ),
                nowUnixMs = NOW + 2,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            repository.commit(transition.transaction)
        })
        val worker = worker(
            store = store,
            events = events,
            scheduler = scheduler,
            prepare = {
                desiredArtifact().copy(validUntilUnixSeconds = VALID_UNTIL_SECONDS)
            },
            expiryWakeScheduler = expiry,
            repository = repository,
        )

        val result = worker.execute(scenario.claim, NOW + 2)

        assertTrue(result is AndroidPlatformReloadPrepareWorkerResult.TerminalRejected)
        assertEquals(listOf("core", "expiry", "commit"), events)
        assertEquals(1, store.commitCount)
        assertTrue(scheduler.tickets.isEmpty())
        assertEquals(AndroidHostCommandState.RejectedTerminal, store.current.command().state)
        assertEquals(
            AndroidHostCommandEffectState.FailedTerminal,
            store.current.effect(scenario.prepareEffectID).state,
        )
    }

    private fun worker(
        store: FakeStore,
        events: MutableList<String>,
        scheduler: RecordingScheduler,
        expiryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler =
            AndroidPlatformNoOpDurableRecoveryWakeScheduler,
        repository: AndroidPlatformStateRepository = AndroidPlatformStateRepository(store),
        nativeTopology: AndroidPlatformNativeRuntimeTopologyObservationPort =
            AndroidPlatformNativeRuntimeTopologyObservationPort {
                error("preferences Reload must not observe native topology during preparation")
            },
        prepare: (AndroidTunnelArtifactRequest) -> AndroidPreparedTunnelArtifact = {
            desiredArtifact()
        },
    ) = AndroidPlatformReloadPrepareOutboxWorker(
        repository = repository,
        coreArtifact = AndroidPlatformReloadCoreArtifactPort { request ->
            events += "core"
            prepare(request)
        },
        scheduler = scheduler,
        nativeTopology = nativeTopology,
        controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET_PORT,
        expiryWakeScheduler = expiryWakeScheduler,
    )

    private class RecordingExpiryWake(
        private val events: MutableList<String>,
        private val fail: Boolean = false,
        private val onArm: () -> Unit = {},
    ) : AndroidPlatformDurableRecoveryWakeScheduler {
        val requests = mutableListOf<AndroidPlatformDecisionCacheExpiryWakeArmRequest>()

        override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) = Unit

        override fun armDecisionCacheExpiry(
            request: AndroidPlatformDecisionCacheExpiryWakeArmRequest,
        ) {
            events += "expiry"
            if (fail) error("expiry wake unavailable")
            requests += request
            onArm()
        }
    }

    private fun claimedReload(
        payload: String = validPayload(),
        nonce: String = "1",
    ): ClaimedScenario {
        val current = activeAuthority()
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
            operation = AndroidHostCommandOperation.ApplyTunnelPreferences,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray(StandardCharsets.UTF_8))}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = APPLIED_CURSOR,
        )
        val prepareEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val reloadEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 2)
        val reserved = (
            AndroidPlatformReloadAuthorityTransitionPolicy.reserveReload(
                current = current,
                command = command,
                expectedHostStateVersion = current.host.version,
                expectedPreferencesGeneration = 3,
                newSmartRouting = true,
                applied = appliedMaterialization(),
                prepareEffectID = prepareEffectID,
                nowUnixMs = NOW,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved.host,
            effectID = prepareEffectID,
            leaseOwner = "reload-prepare-worker",
            leaseUntilUnixMs = NOW + 100,
            nowUnixMs = NOW + 1,
        )
        return ClaimedScenario(
            authority = reserved.withHost(claimed.next),
            claim = requireNotNull(claimed.claim),
            prepareEffectID = prepareEffectID,
            reloadEffectID = reloadEffectID,
        )
    }

    private fun claimedCoreRuntimeReload(): ClaimedScenario {
        val current = activeAuthority()
        val coreRef = AndroidCommittedCoreMutationRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"c".repeat(32)}",
            operation = app.netpilot.contract.v1.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
            payloadFingerprint = "sha256:${"d".repeat(64)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        val payload = AndroidCoreRuntimeReloadPayloadCodec.encode(
            AndroidCoreRuntimeReloadPayload(
                coreRef = coreRef,
                profileID = PROFILE_ID,
                targetCoreStateVersion = CORE_DESIRED,
            ),
        )
        val ref = AndroidHostCommandRef(
            logicalID = AndroidCoreRuntimeReloadPayloadCodec.internalLogicalID(coreRef),
            operation = AndroidHostCommandOperation.ReconcileCoreRuntimeMutation,
            payloadFingerprint = payload.fingerprint,
            createdUnixMs = coreRef.createdUnixMs,
            expiresUnixMs = coreRef.expiresUnixMs,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload.canonicalJSON,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = APPLIED_CURSOR,
        )
        val prepareEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val reloadEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 2)
        val reserved = (
            AndroidPlatformCoreRuntimeCommitAuthorityTransitionPolicy.reserve(
                current = current,
                command = command,
                applied = appliedMaterialization(),
                prepareEffectID = prepareEffectID,
                nowUnixMs = NOW,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved.host,
            effectID = prepareEffectID,
            leaseOwner = "core-reload-prepare-worker",
            leaseUntilUnixMs = NOW + 100,
            nowUnixMs = NOW + 1,
        )
        return ClaimedScenario(
            authority = reserved.withHost(claimed.next),
            claim = requireNotNull(claimed.claim),
            prepareEffectID = prepareEffectID,
            reloadEffectID = reloadEffectID,
        )
    }

    private fun activeAuthority(): AndroidPlatformStateAuthority {
        val applied = appliedMaterialization()
        val session = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = APPLIED_CURSOR.ref,
            revision = APPLIED_CURSOR.revision,
            config = APPLIED_CONFIG,
            configHash = applied.descriptor.sha256,
            profileID = PROFILE_ID,
            smartRouting = false,
            clashPort = CLASH_PORT,
            updatedAt = APPLIED_CURSOR.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_APPLIED),
            configCoreStateVersion = CORE_APPLIED,
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = version(1),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                    AndroidTunnelArtifactOwner(APPLIED_CURSOR, applied.descriptor),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = 0,
            ),
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", false, 3),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 0,
        )
    }

    private fun appliedMaterialization() = AndroidPlatformTunnelSessionMaterialization(
        cursor = APPLIED_CURSOR,
        descriptor = appliedDescriptor(),
        config = APPLIED_CONFIG,
        profileID = PROFILE_ID,
        clashPort = CLASH_PORT,
    )

    private fun appliedDescriptor() = descriptor(APPLIED_CONFIG, CORE_APPLIED, false)

    private fun desiredDescriptor() = descriptor(DESIRED_CONFIG, CORE_DESIRED, true)

    private fun descriptor(
        config: String,
        source: AndroidCoreStateVersion,
        smartRouting: Boolean,
    ): AndroidTunnelArtifactDescriptor {
        val bytes = config.toByteArray(StandardCharsets.UTF_8)
        return AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
            AndroidTunnelArtifactProvenance(source, smartRouting),
        )
    }

    private fun desiredArtifact() = AndroidPreparedTunnelArtifact(
        profileID = PROFILE_ID,
        sourceStateVersion = CORE_DESIRED,
        config = DESIRED_CONFIG,
        configHash = sha256(DESIRED_CONFIG.toByteArray(StandardCharsets.UTF_8)),
    )

    private fun validPayload(): String = "{" +
        "\"expected_host_state_version\":{" +
        "\"generation\":1,\"lineage\":\"$HOST_LINEAGE\"}," +
        "\"expected_preferences_generation\":3," +
        "\"expected_tunnel\":{" +
        "\"session\":{" +
        "\"ref\":{\"generation\":1,\"opaque_id\":\"${"a".repeat(64)}\"}," +
        "\"revision\":1,\"updated_unix_ms\":${APPLIED_CURSOR.updatedUnixMs}}}," +
        "\"smart_routing\":true}"

    private fun AndroidPlatformStateAuthority.withHost(host: AndroidHostDurableAggregate) = copy(
        host = host,
    )

    private fun AndroidPlatformStateAuthority.command(): AndroidHostCommandRecord =
        host.commands.values.single { it.ref.operation == AndroidHostCommandOperation.ApplyTunnelPreferences }

    private fun AndroidPlatformStateAuthority.effect(effectID: String): AndroidHostCommandEffect =
        host.effectHistories.values.flatten().single { it.effectID == effectID }

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private data class ClaimedScenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
        val prepareEffectID: String,
        val reloadEffectID: String,
    )

    private enum class CommitMode {
        Normal,
        Conflict,
        UncertainExact,
        UncertainDifferent,
    }

    private class RecordingScheduler(
        private val events: MutableList<String>,
        private var failuresRemaining: Int = 0,
    ) : AndroidPlatformReloadPostCommitScheduler {
        val tickets = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()

        override fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket) {
            events += "schedule"
            if (failuresRemaining > 0) {
                failuresRemaining -= 1
                throw IllegalStateException("scheduler unavailable after commit")
            }
            tickets += ticket
        }
    }

    private class FakeStore(
        initial: AndroidPlatformStateAuthority,
        private val events: MutableList<String>,
    ) : AndroidPlatformStateStore {
        var current = initial
            private set
        var commitCount = 0
            private set
        var lastArtifactWrites = emptyList<AndroidPlatformArtifactContentWrite>()
            private set
        var commitMode = CommitMode.Normal

        override fun load(): AndroidPlatformStateAuthority = current

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult =
            AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            events += "commit"
            val fence = AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
            if (
                candidate.expectedHostStateVersion != current.host.version ||
                candidate.expectedArtifactFence != fence
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            return when (commitMode) {
                CommitMode.Normal -> applyCommit(candidate)
                CommitMode.Conflict -> AndroidPlatformStateCommitResult.Conflict(current.host.version)
                CommitMode.UncertainExact -> {
                    applyCommit(candidate)
                    throw uncertainty()
                }
                CommitMode.UncertainDifferent -> {
                    current = candidate.authority.copy(
                        host = candidate.authority.host.copy(dedupeFloorUnixMs = 1),
                        dedupeFloorUnixMs = 1,
                    )
                    throw uncertainty()
                }
            }
        }

        private fun applyCommit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            current = candidate.authority
            lastArtifactWrites = candidate.artifactWrites.toList()
            commitCount += 1
            return AndroidPlatformStateCommitResult.Committed(current.host.version)
        }

        private fun uncertainty() = AndroidPlatformStateStoreWriteUncertainException(
            "commit acknowledgement was lost",
            IllegalStateException("transport closed"),
        )

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult =
            AndroidPlatformPermissionResultCommitResult.Conflict(current.host.version)

        override fun close() = Unit
    }

    private companion object {
        const val NOW = 9_000_000L
        const val VALID_UNTIL_SECONDS = 9_100L
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        const val PROFILE_ID = "profile-reload"
        const val CLASH_PORT = 7890
        const val APPLIED_CONFIG = "{\"mode\":\"rule\",\"smart\":false}"
        const val DESIRED_CONFIG = "{\"mode\":\"rule\",\"smart\":true}"
        val CORE_APPLIED = AndroidCoreStateVersion("s1:${"2".repeat(32)}", 8)
        val CORE_DESIRED = AndroidCoreStateVersion("s1:${"2".repeat(32)}", 9)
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
    }
}

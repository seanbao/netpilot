package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformStartPrepareOutboxWorkerTest {
    @Test
    fun `original policy is propagated and mismatched proof rejects before native successor or permission`() {
        val expected = "sha256:" + "7".repeat(64)
        val payload = validPayload(false).removeSuffix("}") + ",\"expected_routing_policy_sha256\":\"$expected\"}"
        for (actual in listOf(expected, "sha256:" + "8".repeat(64), null)) {
            val scenario = claimedStart(payload)
            val events = mutableListOf<String>()
            val store = FakeStore(scenario.authority, events)
            val scheduler = RecordingScheduler(events)
            val executor = worker(store, events, scheduler, AndroidPlatformStartPermissionDecision.Granted,
                prepare = { request ->
                    assertEquals(expected, request.expectedRoutingPolicySHA256)
                    preparedArtifact(request.profileID).copy(routingPolicySHA256 = actual)
                })
            val result = executor.execute(scenario.claim, NOW + 2)
            if (actual == expected) {
                assertTrue(result is AndroidPlatformStartPrepareWorkerResult.Committed)
            } else {
                val rejected = result as AndroidPlatformStartPrepareWorkerResult.TerminalRejected
                assertEquals(AndroidHostCommandState.RejectedTerminal, rejected.authority.command().state)
                assertTrue("permission" !in events && "schedule" !in events)
                assertTrue(rejected.authority.host.effectHistories.values.flatten().none { it.kind == AndroidHostCommandEffectKind.StartNativeTunnel })
            }
        }
    }

    @Test
    fun `persisted malformed policy expectation rejects before external preparation`() {
        val payload = validPayload(false).removeSuffix("}") + ",\"expected_routing_policy_sha256\":\"not-a-policy\"}"
        val scenario = claimedStart(payload)
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val result = worker(store, events, RecordingScheduler(events), AndroidPlatformStartPermissionDecision.Granted)
            .execute(scenario.claim, NOW + 2) as AndroidPlatformStartPrepareWorkerResult.TerminalRejected
        assertEquals(listOf("commit"), events)
        assertEquals(AndroidHostCommandState.RejectedTerminal, result.authority.command().state)
    }

    @Test
    fun `Granted preparation commits deterministic native successor before wake`() {
        val scenario = claimedStart(validPayload(smartRouting = false))
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val scheduler = RecordingScheduler(events)
        var coreRequest: AndroidTunnelArtifactRequest? = null
        var controllerSecretSession: AndroidTunnelSessionRef? = null
        val worker = worker(
            store = store,
            events = events,
            scheduler = scheduler,
            decision = AndroidPlatformStartPermissionDecision.Granted,
            prepare = { request ->
                coreRequest = request
                preparedArtifact(request.profileID)
            },
            controllerSecret = AndroidMihomoControllerSecretPort { session ->
                controllerSecretSession = session
                TEST_MIHOMO_CONTROLLER_SECRET
            },
        )

        val result = worker.execute(scenario.claim, NOW + 2)
            as AndroidPlatformStartPrepareWorkerResult.Committed
        val authority = result.authority
        val desiredCursor = AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
            scenario.claim.commandRef,
            current = null,
            nowUnixMs = scenario.authority.effect(scenario.prepareEffectID).updatedUnixMs,
        )
        val successorID = AndroidPlatformHostCommandIdentityPolicy.effectID(
            scenario.claim.commandRef,
            2,
        )

        assertEquals(AndroidPlatformStartPermissionRoute.AlreadyGranted(successorID), result.permissionRoute)
        assertEquals(PROFILE_ID, coreRequest?.profileID)
        assertEquals(false, coreRequest?.smartRouting)
        assertEquals(CLASH_PORT, coreRequest?.clashPort)
        assertEquals(TEST_MIHOMO_CONTROLLER_SECRET, coreRequest?.controllerSecret)
        assertEquals(desiredCursor.ref, controllerSecretSession)
        assertEquals(listOf("clash", "core", "permission", "commit", "schedule"), events)
        assertEquals(AndroidTunnelSessionPhase.Active, authority.tunnelSession?.phase)
        assertEquals(desiredCursor, authority.tunnelSession?.cursor())
        assertEquals(AndroidRuntimeApplyState.Pending, authority.tunnelSession?.runtimeApply?.state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, authority.host.artifactLifecycle.phase)
        assertEquals(AndroidHostCommandEffectKind.StartNativeTunnel, authority.effect(successorID).kind)
        assertEquals(AndroidHostCommandEffectState.Ready, authority.effect(successorID).state)
        assertTrue(authority.permissionRequests.isEmpty())
        assertEquals(
            AndroidPlatformHostCommandIdentityPolicy.proofID(
                scenario.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            authority.effect(scenario.prepareEffectID).lastProof?.proofID,
        )
        assertEquals(successorID, scheduler.tickets.single().effectID)
        assertEquals(1, store.commitCount)
        assertEquals(1, store.lastArtifactWrites.size)
        assertArrayEquals(CONFIG.toByteArray(), store.lastArtifactWrites.single().bytes())
    }

    @Test
    fun `persisted establish-only Start never decides or requests permission even after replay`() {
        val scenario = claimedStart(establishOnlyPayload())
        val events = mutableListOf<String>()
        val store = FakeStore(
            AndroidPlatformStateAuthoritySqlRowCodec.decode(
                AndroidPlatformStateAuthoritySqlRowCodec.encode(scenario.authority),
            ),
            events,
        )
        val scheduler = RecordingScheduler(events)
        val worker = worker(store, events, scheduler, AndroidPlatformStartPermissionDecision.Required)

        val result = worker.execute(scenario.claim, NOW + 2)
            as AndroidPlatformStartPrepareWorkerResult.Committed
        val successorID = AndroidPlatformHostCommandIdentityPolicy.effectID(scenario.claim.commandRef, 2)
        assertEquals(AndroidPlatformStartPermissionRoute.EstablishOnly(successorID), result.permissionRoute)
        assertEquals(listOf("clash", "core", "commit", "schedule"), events)
        assertEquals(AndroidHostCommandState.Running, result.authority.command().state)
        assertEquals(AndroidRuntimeApplyState.Pending, result.authority.tunnelSession?.runtimeApply?.state)
        assertTrue(result.authority.permissionRequests.isEmpty())
        assertEquals(AndroidHostCommandEffectKind.StartNativeTunnel, result.authority.effect(successorID).kind)
        assertEquals(AndroidHostCommandEffectState.Ready, result.authority.effect(successorID).state)

        val restartedStore = FakeStore(
            AndroidPlatformStateAuthoritySqlRowCodec.decode(
                AndroidPlatformStateAuthoritySqlRowCodec.encode(result.authority),
            ),
            events,
        )
        val replayed = worker(restartedStore, events, scheduler, AndroidPlatformStartPermissionDecision.Required)
            .execute(scenario.claim, NOW + 3) as AndroidPlatformStartPrepareWorkerResult.Replayed
        assertTrue(replayed.rewokeReadySuccessor)
        assertEquals(listOf("clash", "core", "commit", "schedule", "schedule"), events)
        assertEquals(listOf(successorID, successorID), scheduler.tickets.map { it.effectID })
    }

    @Test
    fun `changing persisted permission mode without its Host fingerprint fails closed`() {
        val scenario = claimedStart(validPayload(smartRouting = false))
        val rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(scenario.authority)
        val command = rows.base.hostCommands.single().copy(canonicalPayload = establishOnlyPayload())
        val tampered = rows.copy(base = rows.base.copy(hostCommands = listOf(command)))

        assertThrows(AndroidPlatformStateAuthoritySqlRowsException::class.java) {
            AndroidPlatformStateAuthoritySqlRowCodec.decode(tampered)
        }
    }

    @Test
    fun `Required preparation persists deterministic permission correlation and wake`() {
        val scenario = claimedStart(validPayload(smartRouting = null))
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val scheduler = RecordingScheduler(events)
        val worker = worker(
            store,
            events,
            scheduler,
            AndroidPlatformStartPermissionDecision.Required,
        )

        val result = worker.execute(scenario.claim, NOW + 2)
            as AndroidPlatformStartPrepareWorkerResult.Committed
        val authority = result.authority
        val successorID = AndroidPlatformHostCommandIdentityPolicy.effectID(
            scenario.claim.commandRef,
            2,
        )
        val registration = authority.permissionRequests.single()

        assertEquals(AndroidPlatformStartPermissionRoute.Request(successorID, registration), result.permissionRoute)
        assertEquals(AndroidTunnelSessionPhase.PendingPermission, authority.tunnelSession?.phase)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, authority.host.artifactLifecycle.phase)
        assertEquals(AndroidHostCommandEffectKind.RequestVpnPermission, authority.effect(successorID).kind)
        assertEquals(AndroidHostCommandEffectState.Ready, authority.effect(successorID).state)
        assertEquals(
            AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(scenario.claim.commandRef),
            registration.requestCode,
        )
        assertEquals(authority.tunnelSession?.ref, registration.ref)
        assertEquals(NOW + 2, registration.requestedAt)
        assertEquals(true, authority.tunnelSession?.smartRouting)
        assertEquals(successorID, scheduler.tickets.single().effectID)
    }

    @Test
    fun `stale rebound and expired claims release no external call`() {
        val scenario = claimedStart(validPayload(false))
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val worker = worker(
            store,
            events,
            RecordingScheduler(events),
            AndroidPlatformStartPermissionDecision.Granted,
        )

        assertThrows(AndroidPlatformStartPrepareWorkerException::class.java) {
            worker.execute(scenario.claim.copy(attempt = scenario.claim.attempt + 1), NOW + 2)
        }
        assertTrue(events.isEmpty())
        assertEquals(0, store.commitCount)

        assertThrows(AndroidPlatformStartPrepareWorkerException::class.java) {
            worker.execute(scenario.claim, scenario.claim.leaseUntilUnixMs)
        }
        assertTrue(events.isEmpty())
        assertEquals(0, store.commitCount)
    }

    @Test
    fun `strict payload rejection terminalizes claim without calling external ports`() {
        val invalidPayloads = listOf(
            "{\"profile_id\":\"$PROFILE_ID\",\"smart_routing\":false,\"extra\":1}",
            "{\"profile_id\":\"$PROFILE_ID\",\"smart_routing\":\"false\"}",
            "{\"profile_id\":\"$PROFILE_ID\",\"vpn_permission_mode\":\"unknown\"}",
            "{\"profile_id\":\"$PROFILE_ID\",\"vpn_permission_mode\":true}",
            "{\"profile_id\":\"$PROFILE_ID\",\"vpn_permission_mode\":null}",
        )
        invalidPayloads.forEachIndexed { index, payload ->
            val scenario = claimedStart(payload, nonce = (index + 3).toString())
            val events = mutableListOf<String>()
            val store = FakeStore(scenario.authority, events)
            val worker = worker(
                store,
                events,
                RecordingScheduler(events),
                AndroidPlatformStartPermissionDecision.Granted,
            )

            val result = worker.execute(scenario.claim, NOW + 2)
                as AndroidPlatformStartPrepareWorkerResult.TerminalRejected

            assertEquals(listOf("commit"), events)
            assertEquals(AndroidHostCommandState.RejectedTerminal, result.authority.command().state)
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
        }
    }

    @Test
    fun `terminal Core rejection commits while retryable failure preserves exact claim`() {
        val terminal = claimedStart(validPayload(false), nonce = "5")
        val terminalEvents = mutableListOf<String>()
        val terminalStore = FakeStore(terminal.authority, terminalEvents)
        val terminalWorker = worker(
            store = terminalStore,
            events = terminalEvents,
            scheduler = RecordingScheduler(terminalEvents),
            decision = AndroidPlatformStartPermissionDecision.Granted,
            prepare = { throw AndroidTunnelArtifactRejectedException("profile cannot be prepared") },
        )

        val rejected = terminalWorker.execute(terminal.claim, NOW + 2)
            as AndroidPlatformStartPrepareWorkerResult.TerminalRejected
        assertEquals(listOf("clash", "core", "commit"), terminalEvents)
        assertEquals(AndroidHostCommandState.RejectedTerminal, rejected.authority.command().state)

        val retryable = claimedStart(validPayload(false), nonce = "6")
        val retryableEvents = mutableListOf<String>()
        val retryableStore = FakeStore(retryable.authority, retryableEvents)
        val failure = AndroidTunnelArtifactRetryableException("Core is temporarily unavailable")
        val retryableWorker = worker(
            store = retryableStore,
            events = retryableEvents,
            scheduler = RecordingScheduler(retryableEvents),
            decision = AndroidPlatformStartPermissionDecision.Granted,
            prepare = { throw failure },
        )

        assertSame(
            failure,
            assertThrows(AndroidTunnelArtifactRetryableException::class.java) {
                retryableWorker.execute(retryable.claim, NOW + 2)
            },
        )
        assertEquals(listOf("clash", "core"), retryableEvents)
        assertEquals(0, retryableStore.commitCount)
        assertEquals(
            AndroidHostCommandEffectState.Claimed,
            retryableStore.current.effect(retryable.prepareEffectID).state,
        )
    }

    @Test
    fun `scheduler crash after commit is recovered by late replay without rerunning Core`() {
        val scenario = claimedStart(validPayload(false), nonce = "7")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val scheduler = RecordingScheduler(events, failuresRemaining = 1)
        var coreCalls = 0
        var permissionCalls = 0
        val worker = AndroidPlatformStartPrepareOutboxWorker(
            repository = AndroidPlatformStateRepository(store),
            coreArtifact = AndroidPlatformStartCoreArtifactPort { request ->
                events += "core"
                coreCalls += 1
                preparedArtifact(request.profileID)
            },
            permissionDecision = AndroidPlatformStartPermissionDecisionPort {
                events += "permission"
                permissionCalls += 1
                AndroidPlatformStartPermissionDecision.Granted
            },
            clashPort = AndroidPlatformStartClashPortPort {
                events += "clash"
                CLASH_PORT
            },
            controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET_PORT,
            scheduler = scheduler,
        )

        assertThrows(IllegalStateException::class.java) {
            worker.execute(scenario.claim, NOW + 2)
        }
        val commitsAfterFirst = store.commitCount
        val replay = worker.execute(scenario.claim, NOW + 3)
            as AndroidPlatformStartPrepareWorkerResult.Replayed

        assertTrue(replay.rewokeReadySuccessor)
        assertEquals(1, coreCalls)
        assertEquals(1, permissionCalls)
        assertEquals(commitsAfterFirst, store.commitCount)
        assertEquals(1, scheduler.tickets.size)
        assertEquals(
            AndroidPlatformHostCommandIdentityPolicy.effectID(scenario.claim.commandRef, 2),
            scheduler.tickets.single().effectID,
        )
        assertEquals("schedule", events.last())
    }

    @Test
    fun `decision-cache deadline is durably armed before Start Authority commit`() {
        val scenario = claimedStart(validPayload(false), nonce = "8")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val expiry = RecordingExpiryWake(events)
        val worker = worker(
            store = store,
            events = events,
            scheduler = RecordingScheduler(events),
            decision = AndroidPlatformStartPermissionDecision.Granted,
            prepare = { request ->
                preparedArtifact(request.profileID).copy(validUntilUnixSeconds = VALID_UNTIL_SECONDS)
            },
            expiryWakeScheduler = expiry,
        )

        worker.execute(scenario.claim, NOW + 2)

        val desiredCursor = AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
            scenario.claim.commandRef,
            current = null,
            nowUnixMs = scenario.authority.effect(scenario.prepareEffectID).updatedUnixMs,
        )
        assertEquals(listOf("clash", "core", "permission", "expiry", "commit", "schedule"), events)
        assertEquals(
            AndroidPlatformDecisionCacheExpiryWakeArmRequest(
                PROFILE_ID,
                CORE_VERSION,
                AndroidPlatformDecisionCacheExpiryWakeProvenance.Session(desiredCursor),
                VALID_UNTIL_SECONDS * 1_000L,
            ),
            expiry.requests.single(),
        )

        val failing = claimedStart(validPayload(false), nonce = "9")
        val failingEvents = mutableListOf<String>()
        val failingStore = FakeStore(failing.authority, failingEvents)
        assertThrows(AndroidPlatformStartPrepareWorkerRetryableException::class.java) {
            worker(
                store = failingStore,
                events = failingEvents,
                scheduler = RecordingScheduler(failingEvents),
                decision = AndroidPlatformStartPermissionDecision.Granted,
                prepare = { request ->
                    preparedArtifact(request.profileID)
                        .copy(validUntilUnixSeconds = VALID_UNTIL_SECONDS)
                },
                expiryWakeScheduler = RecordingExpiryWake(failingEvents, fail = true),
            ).execute(failing.claim, NOW + 2)
        }
        assertEquals(listOf("clash", "core", "permission", "expiry"), failingEvents)
        assertEquals(0, failingStore.commitCount)
        assertEquals(AndroidHostCommandEffectState.Claimed, failingStore.current.effect(failing.prepareEffectID).state)
    }

    @Test
    fun `frozen Start result replays a terminal winner committed during expiry arm`() {
        val scenario = claimedStart(validPayload(false), nonce = "a")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, events)
        val repository = AndroidPlatformStateRepository(store)
        val scheduler = RecordingScheduler(events)
        val expiry = RecordingExpiryWake(events, onArm = {
            val current = repository.snapshotAuthority()
            val proof = AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                    scenario.claim,
                    AndroidHostCommandEffectProofOutcome.FailedTerminal,
                ),
                claim = scenario.claim,
                outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
                observedUnixMs = NOW + 2,
                externalWitnessID = "core:test:terminal-winner",
                detail = "competing terminal preparation result",
            )
            val transition = AndroidPlatformStateAuthorityTransitionPolicy.rejectStartPreparation(
                current = current,
                prepareProof = proof,
                commandFence = current.command(),
                error = AndroidHostCommandError(
                    AndroidHostCommandErrorCode.FailedPrecondition,
                    "competing terminal preparation result",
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
            decision = AndroidPlatformStartPermissionDecision.Granted,
            expiryWakeScheduler = expiry,
            prepare = { request ->
                preparedArtifact(request.profileID).copy(
                    validUntilUnixSeconds = VALID_UNTIL_SECONDS,
                )
            },
            repository = repository,
        )

        val result = worker.execute(scenario.claim, NOW + 2)

        assertTrue(result is AndroidPlatformStartPrepareWorkerResult.TerminalRejected)
        assertEquals(listOf("clash", "core", "permission", "expiry", "commit"), events)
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
        decision: AndroidPlatformStartPermissionDecision,
        expiryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler =
            AndroidPlatformNoOpDurableRecoveryWakeScheduler,
        prepare: (AndroidTunnelArtifactRequest) -> AndroidPreparedTunnelArtifact = { request ->
            preparedArtifact(request.profileID)
        },
        controllerSecret: AndroidMihomoControllerSecretPort = TEST_MIHOMO_CONTROLLER_SECRET_PORT,
        repository: AndroidPlatformStateRepository = AndroidPlatformStateRepository(store),
    ) = AndroidPlatformStartPrepareOutboxWorker(
        repository = repository,
        coreArtifact = AndroidPlatformStartCoreArtifactPort { request ->
            events += "core"
            prepare(request)
        },
        permissionDecision = AndroidPlatformStartPermissionDecisionPort {
            events += "permission"
            decision
        },
        clashPort = AndroidPlatformStartClashPortPort {
            events += "clash"
            CLASH_PORT
        },
        controllerSecret = controllerSecret,
        scheduler = scheduler,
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

    private fun claimedStart(
        payload: String,
        nonce: String = "1",
    ): ClaimedScenario {
        val initial = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = AndroidHostStateVersion(HOST_LINEAGE, 1),
                tunnelSession = null,
                preferences = null,
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 0,
            ),
        )
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray())}",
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
            targetSession = null,
        )
        val prepareEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val reserved = (
            AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
                initial,
                command,
                prepareEffectID,
                NOW,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved.host,
            prepareEffectID,
            "start-prepare-worker",
            NOW + 100,
            NOW + 1,
        )
        return ClaimedScenario(
            reserved.copy(host = claimed.next),
            requireNotNull(claimed.claim),
            prepareEffectID,
        )
    }

    private fun validPayload(smartRouting: Boolean?): String {
        val smart = smartRouting?.let { ",\"smart_routing\":$it" }.orEmpty()
        return "{\"expected_host_state_version\":{" +
            "\"generation\":1,\"lineage\":\"$HOST_LINEAGE\"}," +
            "\"expected_tunnel\":{\"absent\":true}," +
            "\"profile_id\":\"$PROFILE_ID\"$smart}"
    }

    private fun establishOnlyPayload(): String =
        validPayload(smartRouting = false).removeSuffix("}") +
            ",\"vpn_permission_mode\":\"establish_only\"}"

    private fun preparedArtifact(profileID: String): AndroidPreparedTunnelArtifact =
        AndroidPreparedTunnelArtifact(
            profileID = profileID,
            sourceStateVersion = CORE_VERSION,
            config = CONFIG,
            configHash = sha256(CONFIG.toByteArray()),
        )

    private fun AndroidPlatformStateAuthority.effect(effectID: String): AndroidHostCommandEffect =
        host.effectHistories.values.flatten().single { it.effectID == effectID }

    private fun AndroidPlatformStateAuthority.command(): AndroidHostCommandRecord =
        host.commands.values.single()

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private data class ClaimedScenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
        val prepareEffectID: String,
    )

    private class RecordingScheduler(
        private val events: MutableList<String>,
        private var failuresRemaining: Int = 0,
    ) : AndroidPlatformStartPostCommitScheduler {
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

        override fun load(): AndroidPlatformStateAuthority = current

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            val fence = AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
            if (
                candidate.expectedHostStateVersion != current.host.version ||
                candidate.expectedArtifactFence != fence
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            events += "commit"
            current = candidate.authority
            lastArtifactWrites = candidate.artifactWrites.toList()
            commitCount += 1
            return AndroidPlatformStateCommitResult.Committed(current.host.version)
        }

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
        const val NOW = 5_000_000L
        const val HOST_LINEAGE = "h1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val PROFILE_ID = "profile-start"
        const val CONFIG = "{\"mode\":\"rule\"}"
        const val CLASH_PORT = 7890
        const val VALID_UNTIL_SECONDS = 20_100L
        val CORE_VERSION = AndroidCoreStateVersion("s1:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", 12)
    }
}

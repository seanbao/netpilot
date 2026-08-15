package app.netpilot.android

import java.security.MessageDigest
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformPublishNotificationOutboxWorkerTest {
    @Test
    fun `success publishes once and atomically completes effect and command with exact proof`() {
        val fixture = claimedFixture()
        val store = FakeStore(fixture.authority)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val requests = mutableListOf<AndroidPlatformPublishNotificationRequest>()
        val worker = worker(
            store = store,
            scheduled = scheduled,
            port = AndroidPlatformPublishNotificationPort { request ->
                requests += request
                AndroidPlatformPublishNotificationOutcome.Succeeded("notification:published")
            },
        )

        val result = worker.execute(fixture.claim)

        assertTrue(result is AndroidPlatformPublishNotificationWorkerResult.Committed)
        assertEquals(1, requests.size)
        assertEquals(AndroidHostCommandOperation.UpdateUiPreferences, requests.single().operation)
        assertEquals(fixture.claim.effectID, requests.single().effectID)
        assertEquals(
            AndroidHostCommandEffectPolicy.claimFingerprint(fixture.claim),
            requests.single().claimFingerprint,
        )
        assertEquals(7, requests.single().preferencesGeneration)
        assertEquals(fixture.authority.host.version, requests.single().hostStateVersion)
        assertEquals("zh-CN", requests.single().languageTag)
        assertEquals(AndroidPlatformNotificationContent.NoActive, requests.single().content)
        assertEquals(
            AndroidPlatformNotificationReceiptPolicy.contentHash(
                AndroidPlatformNotificationContent.NoActive,
            ),
            requests.single().contentHash,
        )
        assertNull(requests.single().tunnelPhase)
        assertNull(requests.single().profileID)
        assertFalse(requests.single().recoveryRequired)
        assertFalse(requests.single().corrupt)
        val portFields = AndroidPlatformPublishNotificationRequest::class.java
            .declaredFields
            .map { it.name }
            .toSet()
        assertFalse("command" in portFields)
        assertFalse("claim" in portFields)
        assertFalse("tunnelSession" in portFields)
        assertFalse("preferences" in portFields)
        assertFalse("config" in portFields)
        assertFalse("artifact" in portFields)
        assertEquals(1, store.successfulCommits)
        assertTrue(scheduled.isEmpty())
        val effect = store.current.effect(FIRST_EFFECT_ID)
        val command = store.current.command()
        assertEquals(AndroidHostCommandEffectState.Succeeded, effect.state)
        assertEquals(AndroidHostCommandEffectProofOutcome.Succeeded, effect.lastProof?.outcome)
        assertEquals("notification:published", effect.lastProof?.externalWitnessID)
        assertEquals(AndroidHostCommandState.Committed, command.state)
        assertEquals(AndroidHostCommandPhase.Settled, command.phase)
        assertEquals("{}", command.resultJSON)
        assertNull(command.error)

        val replay = worker.execute(fixture.claim)

        assertTrue(replay is AndroidPlatformPublishNotificationWorkerResult.Replayed)
        assertFalse(
            (replay as AndroidPlatformPublishNotificationWorkerResult.Replayed)
                .rewokeReadySuccessor,
        )
        assertEquals(1, requests.size)
        assertEquals(1, store.successfulCommits)
    }

    @Test
    fun `terminal adapter failure rejects effect and command in one CAS and late replay is read only`() {
        val fixture = claimedFixture()
        val store = FakeStore(fixture.authority)
        val portCalls = AtomicInteger()
        val worker = worker(
            store = store,
            port = AndroidPlatformPublishNotificationPort {
                portCalls.incrementAndGet()
                AndroidPlatformPublishNotificationOutcome.FailedTerminal(
                    externalWitnessID = "notification:terminal",
                    detail = " manager\n rejected ",
                )
            },
        )

        val result = worker.execute(fixture.claim)

        assertTrue(result is AndroidPlatformPublishNotificationWorkerResult.TerminalRejected)
        val effect = store.current.effect(FIRST_EFFECT_ID)
        val command = store.current.command()
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, effect.state)
        assertEquals(AndroidHostCommandEffectProofOutcome.FailedTerminal, effect.lastProof?.outcome)
        assertEquals("manager rejected", effect.lastProof?.detail)
        assertEquals(AndroidHostCommandState.RejectedTerminal, command.state)
        assertEquals(AndroidHostCommandErrorCode.Unavailable, command.error?.code)
        assertEquals("manager rejected", command.error?.message)
        assertFalse(requireNotNull(command.error).retryable)
        assertEquals(1, store.successfulCommits)

        assertTrue(
            worker.execute(fixture.claim) is
                AndroidPlatformPublishNotificationWorkerResult.TerminalRejected,
        )
        assertEquals(1, portCalls.get())
        assertEquals(1, store.successfulCommits)
    }

    @Test
    fun `pre-dispatch rejection writes NotApplied proof releases Ready and schedules delayed retry`() {
        val fixture = claimedFixture()
        val store = FakeStore(fixture.authority)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val retrySchedules = mutableListOf<RetrySchedule>()
        val portCalls = AtomicInteger()
        val worker = worker(
            store = store,
            scheduled = scheduled,
            retrySchedules = retrySchedules,
            port = AndroidPlatformPublishNotificationPort {
                portCalls.incrementAndGet()
                AndroidPlatformPublishNotificationOutcome.RetryableRejectedBeforeDispatch(
                    externalWitnessID = "notification:not-dispatched",
                    detail = " manager\n busy ",
                )
            },
        )

        val result = worker.execute(fixture.claim)

        val rejected = result as AndroidPlatformPublishNotificationWorkerResult.RetryableRejected
        assertFalse(rejected.replayed)
        assertTrue(rejected.scheduledDelayedRetry)
        assertEquals("manager busy", rejected.detail)
        val effect = store.current.effect(FIRST_EFFECT_ID)
        assertEquals(AndroidHostCommandEffectState.Ready, effect.state)
        assertEquals(fixture.claim.attempt, effect.attempt)
        assertNull(effect.leaseOwner)
        assertNull(effect.leaseUntilUnixMs)
        assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied, effect.lastProof?.outcome)
        assertEquals("notification:not-dispatched", effect.lastProof?.externalWitnessID)
        assertNull(effect.lastProof?.detail)
        assertEquals(AndroidHostCommandState.Running, store.current.command().state)
        assertTrue(scheduled.isEmpty())
        assertEquals(listOf(store.current.ticket(FIRST_EFFECT_ID)), retrySchedules.map { it.ticket })
        assertEquals(listOf(NOW + 250L), retrySchedules.map { it.notBeforeUnixMs })
        assertEquals(listOf(fixture.claim.attempt), retrySchedules.map { it.rejectedAttempt })

        val replay = worker.execute(fixture.claim)
            as AndroidPlatformPublishNotificationWorkerResult.RetryableRejected
        assertTrue(replay.replayed)
        assertTrue(replay.scheduledDelayedRetry)
        assertEquals("notification publication was previously not dispatched", replay.detail)
        assertEquals(1, portCalls.get())
        assertEquals(2, retrySchedules.size)
        assertEquals(1, store.successfulCommits)
    }

    @Test
    fun `pre-dispatch release replans against an unrelated Authority winner`() {
        val fixture = claimedFixture()
        val store = FakeStore(
            fixture.authority,
            commitMode = CommitMode.ConflictOnceWithUnrelatedWinner,
        )
        val retrySchedules = mutableListOf<RetrySchedule>()
        val portCalls = AtomicInteger()
        val worker = worker(
            store = store,
            retrySchedules = retrySchedules,
            port = AndroidPlatformPublishNotificationPort {
                portCalls.incrementAndGet()
                AndroidPlatformPublishNotificationOutcome.RetryableRejectedBeforeDispatch(
                    externalWitnessID = "notification:not-dispatched",
                    detail = "manager busy",
                )
            },
        )

        val result = worker.execute(fixture.claim)
            as AndroidPlatformPublishNotificationWorkerResult.RetryableRejected

        assertFalse(result.replayed)
        assertTrue(result.scheduledDelayedRetry)
        assertEquals(1, portCalls.get())
        assertEquals(2, store.commitAttempts)
        assertEquals(1, store.successfulCommits)
        assertEquals(8L, result.authority.preferences?.generation)
        assertEquals(AndroidHostCommandEffectState.Ready, result.authority.effect(FIRST_EFFECT_ID).state)
        assertEquals(listOf(result.authority.ticket(FIRST_EFFECT_ID)), retrySchedules.map { it.ticket })
    }

    @Test
    fun `delayed retry timer failure leaves the committed NotApplied row Ready for process scan`() {
        val fixture = claimedFixture()
        val store = FakeStore(fixture.authority)
        val retryFailure = IllegalStateException("injected timer rejection")
        val worker = worker(
            store = store,
            retryFailure = retryFailure,
            port = AndroidPlatformPublishNotificationPort {
                AndroidPlatformPublishNotificationOutcome.RetryableRejectedBeforeDispatch(
                    externalWitnessID = "notification:not-dispatched",
                    detail = "manager busy",
                )
            },
        )

        val thrown = assertThrows(IllegalStateException::class.java) {
            worker.execute(fixture.claim)
        }

        assertTrue(thrown === retryFailure)
        assertEquals(1, store.successfulCommits)
        assertEquals(AndroidHostCommandEffectState.Ready, store.current.effect(FIRST_EFFECT_ID).state)
        assertEquals(
            AndroidHostCommandEffectProofOutcome.NotApplied,
            store.current.effect(FIRST_EFFECT_ID).lastProof?.outcome,
        )
        assertNull(store.current.effect(FIRST_EFFECT_ID).lastProof?.detail)
    }

    @Test
    fun `uncertain result and thrown adapter exception retain exact claim without a CAS`() {
        listOf<AndroidPlatformPublishNotificationPort>(
            AndroidPlatformPublishNotificationPort {
                AndroidPlatformPublishNotificationOutcome.OutcomeUncertain(" callback lost ")
            },
            AndroidPlatformPublishNotificationPort { error("injected notification crash") },
        ).forEach { port ->
            val fixture = claimedFixture()
            val store = FakeStore(fixture.authority)
            val worker = worker(store = store, port = port)

            assertThrows(AndroidPlatformPublishNotificationOutcomeUncertainException::class.java) {
                worker.execute(fixture.claim)
            }

            assertEquals(0, store.successfulCommits)
            assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect(FIRST_EFFECT_ID).state)
            assertEquals(fixture.claim.leaseOwner, store.current.effect(FIRST_EFFECT_ID).leaseOwner)
        }
    }

    @Test
    fun `wrong kind and expired claim fail before notification publication`() {
        val fixture = claimedFixture()
        val wrongStore = FakeStore(fixture.authority)
        val wrongCalls = AtomicInteger()
        val wrongWorker = worker(
            store = wrongStore,
            port = AndroidPlatformPublishNotificationPort {
                wrongCalls.incrementAndGet()
                AndroidPlatformPublishNotificationOutcome.Succeeded("notification:wrong")
            },
        )

        assertThrows(AndroidPlatformPublishNotificationOutboxException::class.java) {
            wrongWorker.execute(
                fixture.claim.copy(kind = AndroidHostCommandEffectKind.StartNativeTunnel),
            )
        }
        assertEquals(0, wrongStore.loads)
        assertEquals(0, wrongCalls.get())

        val unsupported = claimedFixture(AndroidHostCommandOperation.ApplyTunnelPreferences)
        val unsupportedStore = FakeStore(unsupported.authority)
        val unsupportedCalls = AtomicInteger()
        val unsupportedWorker = worker(
            store = unsupportedStore,
            port = AndroidPlatformPublishNotificationPort {
                unsupportedCalls.incrementAndGet()
                AndroidPlatformPublishNotificationOutcome.Succeeded("notification:unsupported")
            },
        )
        assertThrows(AndroidPlatformPublishNotificationOutboxException::class.java) {
            unsupportedWorker.execute(unsupported.claim)
        }
        assertEquals(0, unsupportedCalls.get())

        val expiredStore = FakeStore(fixture.authority)
        val expiredCalls = AtomicInteger()
        val expiredWorker = worker(
            store = expiredStore,
            now = { fixture.claim.leaseUntilUnixMs },
            port = AndroidPlatformPublishNotificationPort {
                expiredCalls.incrementAndGet()
                AndroidPlatformPublishNotificationOutcome.Succeeded("notification:expired")
            },
        )
        assertThrows(AndroidPlatformPublishNotificationOutboxException::class.java) {
            expiredWorker.execute(fixture.claim)
        }
        assertEquals(0, expiredCalls.get())
        assertEquals(0, expiredStore.successfulCommits)
    }

    @Test
    fun `success CAS loss after publication becomes uncertain and never invokes port twice`() {
        val fixture = claimedFixture()
        val store = FakeStore(fixture.authority, commitMode = CommitMode.Conflict)
        val portCalls = AtomicInteger()
        val worker = worker(
            store = store,
            port = AndroidPlatformPublishNotificationPort {
                portCalls.incrementAndGet()
                AndroidPlatformPublishNotificationOutcome.Succeeded("notification:published")
            },
        )

        assertThrows(AndroidPlatformPublishNotificationOutcomeUncertainException::class.java) {
            worker.execute(fixture.claim)
        }

        assertEquals(1, portCalls.get())
        assertEquals(0, store.successfulCommits)
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect(FIRST_EFFECT_ID).state)
    }

    @Test
    fun `write uncertainty reconciles an exact committed notification without republishing`() {
        val fixture = claimedFixture()
        val store = FakeStore(fixture.authority, commitMode = CommitMode.UncertainApplied)
        val portCalls = AtomicInteger()
        val worker = worker(
            store = store,
            port = AndroidPlatformPublishNotificationPort {
                portCalls.incrementAndGet()
                AndroidPlatformPublishNotificationOutcome.Succeeded("notification:published")
            },
        )

        assertTrue(
            worker.execute(fixture.claim) is AndroidPlatformPublishNotificationWorkerResult.Committed,
        )
        assertEquals(AndroidHostCommandEffectState.Succeeded, store.current.effect(FIRST_EFFECT_ID).state)
        assertTrue(
            worker.execute(fixture.claim) is AndroidPlatformPublishNotificationWorkerResult.Replayed,
        )
        assertEquals(1, portCalls.get())
        assertEquals(1, store.commitAttempts)
    }

    @Test
    fun `late successful predecessor replay validates and wakes exact Ready successor`() {
        val fixture = claimedFixture()
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                fixture.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = fixture.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = NOW,
            externalWitnessID = "notification:first",
        )
        val successorCandidate = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            aggregate = fixture.authority.host,
            effectID = FIRST_EFFECT_ID,
            proof = proof,
            nextSpec = AndroidHostDurableEffectSpec(
                effectID = SECOND_EFFECT_ID,
                kind = AndroidHostCommandEffectKind.PublishNotification,
            ),
            nowUnixMs = NOW,
        )
        val authority = fixture.authority.copy(host = successorCandidate.next)
        val store = FakeStore(authority)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val worker = worker(
            store = store,
            scheduled = scheduled,
            port = AndroidPlatformPublishNotificationPort {
                error("late replay must not publish again")
            },
        )

        val result = worker.execute(fixture.claim)

        assertTrue(result is AndroidPlatformPublishNotificationWorkerResult.Replayed)
        assertTrue(
            (result as AndroidPlatformPublishNotificationWorkerResult.Replayed)
                .rewokeReadySuccessor,
        )
        assertEquals(listOf(authority.ticket(SECOND_EFFECT_ID)), scheduled)
        assertEquals(0, store.successfulCommits)
        assertEquals(AndroidHostCommandState.Running, authority.command().state)
    }

    @Test
    fun `pre-dispatch release CAS loss fails closed while leaving claim recoverable`() {
        val fixture = claimedFixture()
        val store = FakeStore(fixture.authority, commitMode = CommitMode.Conflict)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val retrySchedules = mutableListOf<RetrySchedule>()
        val portCalls = AtomicInteger()
        val worker = worker(
            store = store,
            scheduled = scheduled,
            retrySchedules = retrySchedules,
            port = AndroidPlatformPublishNotificationPort {
                portCalls.incrementAndGet()
                AndroidPlatformPublishNotificationOutcome.RetryableRejectedBeforeDispatch(
                    "notification:not-dispatched",
                    "manager busy",
                )
            },
        )

        assertThrows(AndroidPlatformPublishNotificationOutboxException::class.java) {
            worker.execute(fixture.claim)
        }

        assertEquals(1, portCalls.get())
        assertTrue(scheduled.isEmpty())
        assertTrue(retrySchedules.isEmpty())
        assertEquals(4, store.commitAttempts)
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect(FIRST_EFFECT_ID).state)
    }

    private fun worker(
        store: FakeStore,
        port: AndroidPlatformPublishNotificationPort,
        scheduled: MutableList<AndroidPlatformStatePostCommitWorkTicket> = mutableListOf(),
        retrySchedules: MutableList<RetrySchedule> = mutableListOf(),
        retryFailure: Throwable? = null,
        now: () -> Long = { NOW },
    ): AndroidPlatformPublishNotificationOutboxWorker =
        AndroidPlatformPublishNotificationOutboxWorker(
            repository = AndroidPlatformStateRepository(store),
            notification = port,
            scheduler = AndroidPlatformPublishNotificationPostCommitScheduler { ticket ->
                scheduled += ticket
            },
            retryScheduler = AndroidPlatformNotificationRetryScheduler {
                    ticket, notBeforeUnixMs, rejectedAttempt ->
                retryFailure?.let { throw it }
                retrySchedules += RetrySchedule(ticket, notBeforeUnixMs, rejectedAttempt)
            },
            timeSource = AndroidPlatformPublishNotificationTimeSource { now() },
        )

    private fun claimedFixture(
        operation: AndroidHostCommandOperation = AndroidHostCommandOperation.UpdateUiPreferences,
    ): ClaimedFixture {
        val commandRef = COMMAND_REF.copy(operation = operation)
        val baseline = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = VERSION,
                tunnelSession = null,
                corruptTunnelSnapshot = null,
                preferences = AndroidPlatformPreferences("zh-CN", true, 7),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 1,
            ),
        )
        val command = AndroidHostCommandRecord(
            ref = commandRef,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = commandRef.createdUnixMs,
            updatedUnixMs = commandRef.createdUnixMs,
            terminalUnixMs = null,
        )
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = baseline.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = FIRST_EFFECT_ID,
                kind = AndroidHostCommandEffectKind.PublishNotification,
            ),
            nowUnixMs = NOW - 100,
        )
        val authority = baseline.copy(host = reserved.next)
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = authority.host,
            effectID = FIRST_EFFECT_ID,
            leaseOwner = LEASE_OWNER,
            leaseUntilUnixMs = NOW + LEASE_DURATION_MS,
            nowUnixMs = NOW - 50,
        )
        return ClaimedFixture(
            authority = authority.copy(host = claimed.next),
            claim = requireNotNull(claimed.claim),
        )
    }

    private fun AndroidPlatformStateAuthority.command(): AndroidHostCommandRecord =
        host.commands.getValue(COMMAND_REF.logicalID)

    private fun AndroidPlatformStateAuthority.effect(
        effectID: String,
    ): AndroidHostCommandEffect = host.effectHistories
        .getValue(COMMAND_REF.logicalID)
        .single { it.effectID == effectID }

    private fun AndroidPlatformStateAuthority.ticket(
        effectID: String,
    ): AndroidPlatformStatePostCommitWorkTicket {
        val effect = effect(effectID)
        return AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = host.version,
            commandRef = effect.commandRef,
            effectID = effect.effectID,
            kind = effect.kind,
        )
    }

    private data class ClaimedFixture(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private enum class CommitMode {
        Normal,
        Conflict,
        ConflictOnceWithUnrelatedWinner,
        UncertainApplied,
    }

    private data class RetrySchedule(
        val ticket: AndroidPlatformStatePostCommitWorkTicket,
        val notBeforeUnixMs: Long,
        val rejectedAttempt: Long,
    )

    private class FakeStore(
        initial: AndroidPlatformStateAuthority,
        private val commitMode: CommitMode = CommitMode.Normal,
    ) : AndroidPlatformStateStore {
        @Volatile
        var current = initial
            private set
        var loads = 0
            private set
        var commitAttempts = 0
            private set
        var successfulCommits = 0
            private set
        private var conflictInjected = false

        @Synchronized
        override fun load(): AndroidPlatformStateAuthority {
            loads += 1
            return current
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult =
            AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        @Synchronized
        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            commitAttempts += 1
            if (commitMode == CommitMode.Conflict) {
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            if (
                commitMode == CommitMode.ConflictOnceWithUnrelatedWinner &&
                !conflictInjected
            ) {
                conflictInjected = true
                current = current.copy(
                    host = current.host.copy(
                        version = AndroidHostStateVersion(
                            lineage = current.host.version.lineage,
                            generation = current.host.version.generation + 1,
                        ),
                    ),
                    preferences = requireNotNull(current.preferences).copy(
                        generation = requireNotNull(current.preferences).generation + 1,
                    ),
                )
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            if (
                candidate.expectedHostStateVersion != current.host.version ||
                candidate.expectedArtifactFence != AndroidTunnelArtifactLifecycle.ownerFence(
                    current.host.artifactLifecycle,
                )
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            current = candidate.authority
            if (commitMode == CommitMode.UncertainApplied) {
                throw AndroidPlatformStateStoreWriteUncertainException(
                    "injected notification write uncertainty",
                    IllegalStateException("commit acknowledgement lost"),
                )
            }
            successfulCommits += 1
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
        const val NOW = 1_735_689_600_000L
        const val LEASE_DURATION_MS = 60_000L
        const val LEASE_OWNER = "notification-worker"
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)
        val COMMAND_REF = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 2_000}:${NOW + 120_000}:${"2".repeat(32)}",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = "sha256:${sha256("{}".toByteArray())}",
            createdUnixMs = NOW - 2_000,
            expiresUnixMs = NOW + 120_000,
        )
        val FIRST_EFFECT_ID = "e1:${"3".repeat(32)}"
        val SECOND_EFFECT_ID = "e1:${"4".repeat(32)}"

        fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
            .digest(bytes)
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
    }
}

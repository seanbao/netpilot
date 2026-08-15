package app.netpilot.android

import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformVpnPermissionResultSettlementWorkerTest {
    @Test
    fun `durable grant commits complete Authority once then wakes exact native Start`() {
        val scenario = scenario(granted = true)
        val store = FakeStore(scenario.authority)
        val scheduler = RecordingScheduler()

        val result = worker(store, scheduler).settle(scenario.claim, NOW + 10)

        val committed = result as AndroidPlatformVpnPermissionSettlementResult.Committed
        assertEquals(AndroidPlatformVpnPermissionSettlementDecision.Granted, committed.decision)
        assertEquals(1, store.commits.size)
        assertEquals(emptyList<AndroidPlatformArtifactContentWrite>(), store.commits.single().artifactWrites)
        assertEquals(1, scheduler.tickets.size)
        assertEquals(
            AndroidPlatformHostCommandIdentityPolicy.effectID(scenario.claim.commandRef, 3),
            scheduler.tickets.single().effectID,
        )
        assertEquals(AndroidHostCommandEffectKind.StartNativeTunnel, scheduler.tickets.single().kind)
        assertEquals(AndroidTunnelSessionPhase.Active, committed.authority.tunnelSession?.phase)
        assertEquals(AndroidHostCommandPhase.Dispatched, committed.authority.command().phase)
        assertTrue(committed.authority.permissionRequests.isEmpty())
        val permission = committed.authority.effect(scenario.claim.effectID)
        assertEquals(AndroidHostCommandEffectState.Succeeded, permission.state)
        assertEquals(true, permission.lastProof?.permissionGranted)
        assertEquals(PERMISSION_RESULT_WITNESS, permission.lastProof?.externalWitnessID)
        val successor = committed.authority.effect(scheduler.tickets.single().effectID)
        assertEquals(AndroidHostCommandEffectState.Ready, successor.state)
        assertEquals(scenario.claim.desiredSession, successor.desiredSession)
        assertEquals(scenario.claim.desiredArtifact, successor.desiredArtifact)
    }

    @Test
    fun `durable false result terminalizes denied-or-cancelled Start with stopped fence`() {
        val scenario = scenario(granted = false)
        val store = FakeStore(scenario.authority)
        val scheduler = RecordingScheduler()

        val result = worker(store, scheduler).settle(scenario.claim, NOW + 10)

        val committed = result as AndroidPlatformVpnPermissionSettlementResult.Committed
        assertEquals(
            AndroidPlatformVpnPermissionSettlementDecision.DeniedOrCancelled,
            committed.decision,
        )
        assertEquals(1, store.commits.size)
        assertTrue(scheduler.tickets.isEmpty())
        assertTrue(committed.authority.permissionRequests.isEmpty())
        assertEquals(AndroidTunnelSessionPhase.Stopped, committed.authority.tunnelSession?.phase)
        assertEquals(
            committed.authority.tunnelSession?.cursor(),
            committed.authority.host.artifactLifecycle.durableCursor,
        )
        assertNull(committed.authority.host.lifecycleOwnership.executionOwner)
        assertEquals(AndroidHostCommandState.RejectedTerminal, committed.authority.command().state)
        assertEquals(
            AndroidHostCommandErrorCode.PermissionDenied,
            committed.authority.command().error?.code,
        )
        assertFalse(requireNotNull(committed.authority.command().error).retryable)
        val permission = committed.authority.effect(scenario.claim.effectID)
        assertEquals(AndroidHostCommandEffectState.Succeeded, permission.state)
        assertEquals(false, permission.lastProof?.permissionGranted)
    }

    @Test
    fun `worker refuses to settle before O1 callback result is durable`() {
        val scenario = scenario(granted = null)
        val store = FakeStore(scenario.authority)
        val scheduler = RecordingScheduler()

        assertThrows(AndroidPlatformVpnPermissionSettlementException::class.java) {
            worker(store, scheduler).settle(scenario.claim, NOW + 10)
        }

        assertTrue(store.commits.isEmpty())
        assertTrue(scheduler.tickets.isEmpty())
    }

    @Test
    fun `worker re-reads Authority and rejects every stale claim capability dimension`() {
        val scenario = scenario(granted = true)
        val staleClaims = listOf(
            scenario.claim.copy(effectID = "e1:${"9".repeat(32)}"),
            scenario.claim.copy(ordinal = 3),
            scenario.claim.copy(kind = AndroidHostCommandEffectKind.StartNativeTunnel),
            scenario.claim.copy(
                commandRef = scenario.claim.commandRef.copy(
                    operation = AndroidHostCommandOperation.StopTunnel,
                ),
            ),
            scenario.claim.copy(attempt = scenario.claim.attempt + 1),
            scenario.claim.copy(leaseOwner = "another-permission-worker"),
            scenario.claim.copy(leaseUntilUnixMs = scenario.claim.leaseUntilUnixMs + 1),
            scenario.claim.copy(
                desiredSession = scenario.claim.desiredSession?.copy(
                    revision = requireNotNull(scenario.claim.desiredSession).revision + 1,
                ),
            ),
            scenario.claim.copy(desiredArtifact = DESCRIPTOR.copy(
                provenance = DESCRIPTOR.provenance.copy(smartRouting = true),
            )),
        )

        staleClaims.forEach { stale ->
            val store = FakeStore(scenario.authority)
            val scheduler = RecordingScheduler()
            assertThrows(AndroidPlatformVpnPermissionSettlementException::class.java) {
                worker(store, scheduler).settle(stale, NOW + 10)
            }
            assertTrue(store.commits.isEmpty())
            assertTrue(scheduler.tickets.isEmpty())
        }
    }

    @Test
    fun `expired permission claim becomes Unknown before exact durable grant settles`() {
        val scenario = scenario(granted = true)
        val store = FakeStore(scenario.authority)
        val scheduler = RecordingScheduler()

        val result = worker(store, scheduler).settle(
            scenario.claim,
            scenario.claim.leaseUntilUnixMs + 24 * 60 * 60 * 1_000L,
        )

        val committed = result as AndroidPlatformVpnPermissionSettlementResult.Committed
        assertEquals(AndroidPlatformVpnPermissionSettlementDecision.Granted, committed.decision)
        assertEquals(2, store.commits.size)
        assertEquals(
            AndroidHostCommandEffectState.Unknown,
            store.commits.first().authority.effect(scenario.claim.effectID).state,
        )
        assertEquals(
            AndroidHostCommandEffectState.Succeeded,
            committed.authority.effect(scenario.claim.effectID).state,
        )
        assertEquals(AndroidTunnelSessionPhase.Active, committed.authority.tunnelSession?.phase)
        assertEquals(1, scheduler.tickets.size)
    }

    @Test
    fun `process recovery settles an already Unknown permission claim from durable callback`() {
        val scenario = scenario(granted = true)
        val unknownProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                scenario.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
            ),
            claim = scenario.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = scenario.claim.leaseUntilUnixMs,
            externalWitnessID = "android:vpn-permission:lease-expired",
            detail = "VPN permission callback outlived its claim lease",
        )
        val unknown = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            aggregate = scenario.authority.host,
            effectID = scenario.claim.effectID,
            proof = unknownProof,
            nowUnixMs = scenario.claim.leaseUntilUnixMs,
        )
        val recovered = scenario.authority.copy(
            host = unknown.next,
            dedupeFloorUnixMs = unknown.next.dedupeFloorUnixMs,
        )
        val store = FakeStore(recovered)
        val scheduler = RecordingScheduler()

        val result = worker(store, scheduler).settle(
            scenario.claim,
            scenario.claim.leaseUntilUnixMs + 1,
        )

        val committed = result as AndroidPlatformVpnPermissionSettlementResult.Committed
        assertEquals(AndroidPlatformVpnPermissionSettlementDecision.Granted, committed.decision)
        assertEquals(1, store.commits.size)
        assertEquals(AndroidTunnelSessionPhase.Active, committed.authority.tunnelSession?.phase)
        assertTrue(committed.authority.permissionRequests.isEmpty())
        assertEquals(1, scheduler.tickets.size)
    }

    @Test
    fun `settlement CAS conflict re-reads unrelated winner and schedules exact successor once`() {
        val scenario = scenario(granted = true)
        val store = FakeStore(
            current = scenario.authority,
            conflictWinner = { current ->
                current.copy(
                    host = current.host.copy(version = nextVersion(current.host.version)),
                    preferences = requireNotNull(current.preferences).copy(
                        generation = requireNotNull(current.preferences).generation + 1,
                    ),
                )
            },
        )
        val scheduler = RecordingScheduler()

        val result = worker(store, scheduler).settle(scenario.claim, NOW + 10)

        val committed = result as AndroidPlatformVpnPermissionSettlementResult.Committed
        assertEquals(AndroidPlatformVpnPermissionSettlementDecision.Granted, committed.decision)
        assertEquals(2, store.commits.size)
        assertEquals(2L, committed.authority.preferences?.generation)
        assertEquals(AndroidTunnelSessionPhase.Active, committed.authority.tunnelSession?.phase)
        assertEquals(1, scheduler.attempts)
        assertEquals(1, scheduler.tickets.size)
    }

    @Test
    fun `expired claim barrier conflict re-reads winner before Unknown and exact settlement`() {
        val scenario = scenario(granted = true)
        val store = FakeStore(
            current = scenario.authority,
            conflictWinner = { current ->
                current.copy(
                    host = current.host.copy(version = nextVersion(current.host.version)),
                    preferences = requireNotNull(current.preferences).copy(
                        generation = requireNotNull(current.preferences).generation + 1,
                    ),
                )
            },
        )
        val scheduler = RecordingScheduler()

        val result = worker(store, scheduler).settle(
            scenario.claim,
            scenario.claim.leaseUntilUnixMs + 24 * 60 * 60 * 1_000L,
        )

        val committed = result as AndroidPlatformVpnPermissionSettlementResult.Committed
        assertEquals(AndroidPlatformVpnPermissionSettlementDecision.Granted, committed.decision)
        assertEquals(3, store.commits.size)
        assertEquals(
            AndroidHostCommandEffectState.Unknown,
            store.commits[1].authority.effect(scenario.claim.effectID).state,
        )
        assertEquals(
            AndroidHostCommandEffectState.Succeeded,
            committed.authority.effect(scenario.claim.effectID).state,
        )
        assertEquals(1, scheduler.attempts)
        assertEquals(1, scheduler.tickets.size)
    }

    @Test
    fun `settlement CAS conflict re-reads durable Stop winner as superseded without work`() {
        val scenario = scenario(granted = true)
        lateinit var stopWinner: AndroidPlatformStateAuthority
        val store = FakeStore(
            current = scenario.authority,
            conflictWinner = { current ->
                stopPendingPermission(current, scenario.claim, NOW + 9).also {
                    stopWinner = it
                }
            },
        )
        val scheduler = RecordingScheduler()

        val result = worker(store, scheduler).settle(scenario.claim, NOW + 10)

        val superseded = result as AndroidPlatformVpnPermissionSettlementResult.SupersededByStop
        assertEquals(stopWinner, superseded.authority)
        assertEquals(stopWinner, store.current)
        assertEquals(1, store.commits.size)
        assertTrue(scheduler.tickets.isEmpty())
        assertEquals(0, scheduler.attempts)
    }

    @Test
    fun `bounded continuous CAS conflicts release no successor wake`() {
        val scenario = scenario(granted = true)
        val store = FakeStore(scenario.authority, StoreMode.Conflict)
        val scheduler = RecordingScheduler()

        assertThrows(IllegalStateException::class.java) {
            worker(store, scheduler).settle(scenario.claim, NOW + 10)
        }

        assertTrue(store.commits.size in 2..64)
        assertTrue(scheduler.tickets.isEmpty())
        assertEquals(scenario.authority, store.current)
    }

    @Test
    fun `persistence failure releases no successor wake`() {
        val scenario = scenario(granted = true)
        val store = FakeStore(scenario.authority, StoreMode.FailBeforeWrite)
        val scheduler = RecordingScheduler()

        assertThrows(IllegalStateException::class.java) {
            worker(store, scheduler).settle(scenario.claim, NOW + 10)
        }

        assertEquals(1, store.commits.size)
        assertTrue(scheduler.tickets.isEmpty())
        assertEquals(scenario.authority, store.current)
    }

    @Test
    fun `write uncertainty reconciles exact durable commit before successor wake`() {
        val scenario = scenario(granted = true)
        val store = FakeStore(scenario.authority, StoreMode.UncertainAfterWrite)
        val scheduler = RecordingScheduler()

        val result = worker(store, scheduler).settle(scenario.claim, NOW + 10)

        assertTrue(result is AndroidPlatformVpnPermissionSettlementResult.Committed)
        assertEquals(1, store.commits.size)
        assertEquals(2, store.loadCount)
        assertEquals(1, scheduler.tickets.size)
        assertEquals(store.current, (result as AndroidPlatformVpnPermissionSettlementResult.Committed).authority)
    }

    @Test
    fun `grant late replay only rewakes Ready successor and performs no second commit`() {
        val scenario = scenario(granted = true)
        val store = FakeStore(scenario.authority)
        val scheduler = RecordingScheduler()
        val repository = AndroidPlatformStateRepository(store)
        val worker = AndroidPlatformVpnPermissionResultSettlementWorker(repository, scheduler)
        worker.settle(scenario.claim, NOW + 10)

        val replay = worker.settle(scenario.claim, scenario.claim.leaseUntilUnixMs + 1)

        val replayed = replay as AndroidPlatformVpnPermissionSettlementResult.Replayed
        assertEquals(AndroidPlatformVpnPermissionSettlementDecision.Granted, replayed.decision)
        assertTrue(replayed.rewokeReadySuccessor)
        assertEquals(1, store.commits.size)
        assertEquals(2, scheduler.tickets.size)

        val successorID = AndroidPlatformHostCommandIdentityPolicy.effectID(
            scenario.claim.commandRef,
            3,
        )
        val current = repository.snapshotAuthority()
        val claimedSuccessor = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = current.host,
            effectID = successorID,
            leaseOwner = "native-start-worker",
            leaseUntilUnixMs = NOW + 90_000,
            nowUnixMs = NOW + 20,
        )
        repository.commit(
            claimedSuccessor,
            current.copy(host = claimedSuccessor.next),
        )
        val commitsBeforeAdvancedReplay = store.commits.size

        val advancedReplay = worker.settle(scenario.claim, NOW + 21)

        assertFalse(
            (advancedReplay as AndroidPlatformVpnPermissionSettlementResult.Replayed)
                .rewokeReadySuccessor,
        )
        assertEquals(commitsBeforeAdvancedReplay, store.commits.size)
        assertEquals(2, store.commits.size)
        assertEquals(2, scheduler.tickets.size)
    }

    @Test
    fun `denial late replay has no commit and never invents successor work`() {
        val scenario = scenario(granted = false)
        val store = FakeStore(scenario.authority)
        val scheduler = RecordingScheduler()
        val worker = worker(store, scheduler)
        worker.settle(scenario.claim, NOW + 10)

        val replay = worker.settle(scenario.claim, scenario.claim.leaseUntilUnixMs + 1)

        val replayed = replay as AndroidPlatformVpnPermissionSettlementResult.Replayed
        assertEquals(
            AndroidPlatformVpnPermissionSettlementDecision.DeniedOrCancelled,
            replayed.decision,
        )
        assertFalse(replayed.rewokeReadySuccessor)
        assertEquals(1, store.commits.size)
        assertTrue(scheduler.tickets.isEmpty())
    }

    @Test
    fun `scheduler crash after commit retries as replay without repeating Authority mutation`() {
        val scenario = scenario(granted = true)
        val store = FakeStore(scenario.authority)
        val scheduler = RecordingScheduler(failuresRemaining = 1)
        val worker = worker(store, scheduler)

        assertThrows(IllegalStateException::class.java) {
            worker.settle(scenario.claim, NOW + 10)
        }
        assertEquals(1, store.commits.size)
        assertEquals(1, scheduler.attempts)

        val replay = worker.settle(scenario.claim, NOW + 11)

        assertTrue(replay is AndroidPlatformVpnPermissionSettlementResult.Replayed)
        assertEquals(1, store.commits.size)
        assertEquals(2, scheduler.attempts)
        assertEquals(1, scheduler.tickets.size)
    }

    private fun scenario(granted: Boolean?): Scenario {
        val command = command()
        val prepareID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val reserved = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            current = initialAuthority(),
            command = command,
            prepareEffectID = prepareID,
            nowUnixMs = NOW,
        ).committedAuthority()
        val preparationClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved.host,
            effectID = prepareID,
            leaseOwner = "start-preparation-worker",
            leaseUntilUnixMs = NOW + 30_000,
            nowUnixMs = NOW + 1,
        )
        val preparationAuthority = reserved.copy(host = preparationClaim.next)
        val preparationCapability = requireNotNull(preparationClaim.claim)
        val desired = AndroidPlatformTunnelSessionMaterialization(
            cursor = AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
                command.ref,
                current = null,
                nowUnixMs = NOW + 1,
            ),
            descriptor = DESCRIPTOR,
            config = CONFIG,
            profileID = PROFILE_ID,
            clashPort = CLASH_PORT,
        )
        val permissionID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 2)
        val pending = AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(
            current = preparationAuthority,
            prepareProof = AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                    preparationCapability,
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                ),
                claim = preparationCapability,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = NOW + 2,
                desiredArtifact = DESCRIPTOR,
                externalWitnessID = "core:start-artifact",
            ),
            desired = desired,
            permissionRoute = AndroidPlatformStartPermissionRoute.Request(
                successorEffectID = permissionID,
                registration = AndroidVpnPermissionRequestRegistration(
                    requestCode = AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(
                        command.ref,
                    ),
                    ref = desired.cursor.ref,
                    resultGranted = null,
                    requestedAt = NOW + 3,
                ),
            ),
            nowUnixMs = NOW + 3,
        ).committedAuthority()
        val permissionClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = pending.host,
            effectID = permissionID,
            leaseOwner = "activity-permission-worker",
            leaseUntilUnixMs = LEASE_UNTIL,
            nowUnixMs = NOW + 4,
        )
        val claimed = pending.copy(host = permissionClaim.next)
        val captured = if (granted == null) {
            claimed
        } else {
            claimed.copy(
                host = claimed.host.copy(version = nextVersion(claimed.host.version)),
                permissionRequests = listOf(
                    claimed.permissionRequests.single().copy(resultGranted = granted),
                ),
            )
        }
        return Scenario(
            authority = captured,
            claim = requireNotNull(permissionClaim.claim),
        )
    }

    private fun initialAuthority() = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
        AndroidPlatformStateEnvelope(
            hostStateVersion = VERSION,
            tunnelSession = null,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", false, 1),
            permissionRequests = emptyList(),
            hostCommands = emptyMap(),
            dedupeFloorUnixMs = 0,
        ),
    )

    private fun command(): AndroidHostCommandRecord {
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 120_000}:${"1".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray())}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 120_000,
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

    private fun stopPendingPermission(
        current: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthority {
        val target = requireNotNull(claim.desiredSession)
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW + 5}:${NOW + 120_000}:${"f".repeat(32)}",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray())}",
            createdUnixMs = NOW + 5,
            expiresUnixMs = NOW + 120_000,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = target,
        )
        val transition = AndroidPlatformStopAuthorityTransitionPolicy.cancelPendingPermissionStart(
            current = current,
            command = command,
            stopEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1),
            stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                ref,
                target,
                nowUnixMs,
            ),
            nowUnixMs = nowUnixMs,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        return transition.transaction.authority
    }

    private fun worker(store: FakeStore, scheduler: RecordingScheduler) =
        AndroidPlatformVpnPermissionResultSettlementWorker(
            repository = AndroidPlatformStateRepository(store),
            scheduler = scheduler,
        )

    private fun AndroidPlatformStateAuthorityTransition.committedAuthority():
        AndroidPlatformStateAuthority =
        (this as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority

    private fun AndroidPlatformStateAuthority.command(): AndroidHostCommandRecord =
        host.commands.values.single()

    private fun AndroidPlatformStateAuthority.effect(effectID: String): AndroidHostCommandEffect =
        host.effectHistories.values.flatten().single { it.effectID == effectID }

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun nextVersion(version: AndroidHostStateVersion) = AndroidHostStateVersion(
        lineage = version.lineage,
        generation = version.generation + 1,
    )

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private data class Scenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private enum class StoreMode {
        Normal,
        Conflict,
        FailBeforeWrite,
        UncertainAfterWrite,
    }

    private class FakeStore(
        var current: AndroidPlatformStateAuthority?,
        private val mode: StoreMode = StoreMode.Normal,
        private val conflictWinner: ((AndroidPlatformStateAuthority) -> AndroidPlatformStateAuthority)? = null,
    ) : AndroidPlatformStateStore {
        val commits = mutableListOf<AndroidPlatformStateAuthorityCommit>()
        var loadCount = 0
        private var conflictInjected = false

        override fun load(): AndroidPlatformStateAuthority? {
            loadCount += 1
            return current
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = error("not used")

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            commits += candidate
            val before = requireNotNull(current)
            if (!conflictInjected && conflictWinner != null) {
                conflictInjected = true
                val winner = conflictWinner.invoke(before)
                current = winner
                return AndroidPlatformStateCommitResult.Conflict(winner.host.version)
            }
            if (
                candidate.expectedHostStateVersion != before.host.version ||
                candidate.expectedArtifactFence != AndroidTunnelArtifactLifecycle.ownerFence(
                    before.host.artifactLifecycle,
                )
            ) {
                return AndroidPlatformStateCommitResult.Conflict(before.host.version)
            }
            return when (mode) {
                StoreMode.Conflict -> AndroidPlatformStateCommitResult.Conflict(before.host.version)
                StoreMode.FailBeforeWrite -> throw AndroidPlatformStateStoreException(
                    "injected platform-state write failure",
                )
                StoreMode.UncertainAfterWrite -> {
                    current = candidate.authority
                    throw AndroidPlatformStateStoreWriteUncertainException(
                        "injected uncertain platform-state write",
                        IllegalStateException("commit acknowledgement was lost"),
                    )
                }
                StoreMode.Normal -> {
                    current = candidate.authority
                    AndroidPlatformStateCommitResult.Committed(candidate.authority.host.version)
                }
            }
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult = error("not used")

        override fun close() = Unit
    }

    private class RecordingScheduler(
        private var failuresRemaining: Int = 0,
    ) : AndroidPlatformVpnPermissionPostCommitScheduler {
        val tickets = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        var attempts = 0

        override fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket) {
            attempts += 1
            if (failuresRemaining > 0) {
                failuresRemaining -= 1
                throw IllegalStateException("injected successor wake failure")
            }
            tickets += ticket
        }
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val LEASE_UNTIL = NOW + 60_000
        const val CONFIG = "{\"mode\":\"rule\"}"
        const val PROFILE_ID = "profile-permission-settlement"
        const val CLASH_PORT = 39_100
        const val PERMISSION_RESULT_WITNESS = "android:vpn-permission-result"
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"3".repeat(32)}", 4)
        val CONFIG_BYTES = CONFIG.toByteArray()
        val DESCRIPTOR = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(
                sha256 = MessageDigest.getInstance("SHA-256")
                    .digest(CONFIG_BYTES)
                    .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) },
                sizeBytes = CONFIG_BYTES.size.toLong(),
            ),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = CORE_VERSION,
                smartRouting = false,
            ),
        )
    }
}

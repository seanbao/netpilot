package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

class AndroidPlatformOutboxClaimCoordinatorTest {
    @Test
    fun `Ready wake is re-read and claimed through one complete Host CAS`() {
        val scenario = reservedStart()
        val store = FakeStore(scenario.authority)
        val coordinator = AndroidPlatformOutboxClaimCoordinator(AndroidPlatformStateRepository(store))

        val result = coordinator.claim(
            scenario.ticket,
            leaseOwner = "outbox-worker",
            leaseUntilUnixMs = NOW + 1_000,
            nowUnixMs = NOW + 1,
        ) as AndroidPlatformOutboxClaimResult.Claimed

        assertEquals(scenario.authority.host.version.generation + 1, result.authority.host.version.generation)
        assertEquals(AndroidHostCommandEffectState.Claimed, result.authority.effect().state)
        assertEquals(scenario.ticket.effectID, result.claim.effectID)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `duplicate wake never releases an already claimed effect twice`() {
        val scenario = reservedStart()
        val store = FakeStore(scenario.authority)
        val coordinator = AndroidPlatformOutboxClaimCoordinator(AndroidPlatformStateRepository(store))
        coordinator.claim(scenario.ticket, "outbox-worker", NOW + 1_000, NOW + 1)

        val duplicate = coordinator.claim(
            scenario.ticket,
            "outbox-worker",
            NOW + 1_000,
            NOW + 2,
        ) as AndroidPlatformOutboxClaimResult.NotClaimable

        assertEquals(AndroidHostCommandEffectState.Claimed, duplicate.state)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `wrong kind absent effect and future authority tickets fail closed`() {
        val scenario = reservedStart()
        val coordinator = AndroidPlatformOutboxClaimCoordinator(
            AndroidPlatformStateRepository(FakeStore(scenario.authority)),
        )

        assertThrows(AndroidPlatformOutboxClaimException::class.java) {
            coordinator.claim(
                scenario.ticket.copy(kind = AndroidHostCommandEffectKind.PublishNotification),
                "outbox-worker",
                NOW + 1_000,
                NOW + 1,
            )
        }
        assertThrows(AndroidPlatformOutboxClaimException::class.java) {
            coordinator.claim(
                scenario.ticket.copy(effectID = "e1:${"f".repeat(32)}"),
                "outbox-worker",
                NOW + 1_000,
                NOW + 1,
            )
        }
        assertThrows(AndroidPlatformOutboxClaimException::class.java) {
            coordinator.claim(
                scenario.ticket.copy(
                    committedHostStateVersion = AndroidHostStateVersion(HOST_LINEAGE, 99),
                ),
                "outbox-worker",
                NOW + 1_000,
                NOW + 1,
            )
        }
    }

    @Test
    fun `claim owns wake validation and planning through commit against direct writers`() {
        val scenario = reservedStart()
        val loadEntered = CountDownLatch(1)
        val releaseLoad = CountDownLatch(1)
        val storeCommitEntered = CountDownLatch(1)
        val store = FakeStore(scenario.authority).apply {
            loadAction = {
                loadEntered.countDown()
                check(releaseLoad.await(5, TimeUnit.SECONDS)) {
                    "timed out waiting to release the claim Authority load"
                }
            }
            commitEnteredAction = storeCommitEntered::countDown
        }
        val repository = AndroidPlatformStateRepository(store)
        val coordinator = AndroidPlatformOutboxClaimCoordinator(repository)
        val competing = claimCommit(
            current = scenario.authority,
            ticket = scenario.ticket,
            leaseOwner = "competing-writer",
            leaseUntilUnixMs = NOW + 2_000,
            nowUnixMs = NOW + 1,
        )
        val executor = Executors.newFixedThreadPool(2)

        try {
            val atomic = executor.submit<AndroidPlatformOutboxClaimResult> {
                coordinator.claim(
                    scenario.ticket,
                    leaseOwner = "outbox-worker",
                    leaseUntilUnixMs = NOW + 1_000,
                    nowUnixMs = NOW + 1,
                )
            }
            assertTrue(loadEntered.await(2, TimeUnit.SECONDS))
            val directStarted = CountDownLatch(1)
            val direct = executor.submit<Result<AndroidPlatformStateAuthority>> {
                directStarted.countDown()
                runCatching { repository.commit(competing) }
            }
            assertTrue(directStarted.await(2, TimeUnit.SECONDS))

            assertFalse(storeCommitEntered.await(250, TimeUnit.MILLISECONDS))
            releaseLoad.countDown()

            val claimed = atomic.get(2, TimeUnit.SECONDS) as AndroidPlatformOutboxClaimResult.Claimed
            assertEquals("outbox-worker", claimed.claim.leaseOwner)
            assertTrue(
                direct.get(2, TimeUnit.SECONDS).exceptionOrNull() is
                    AndroidPlatformStateConflictException,
            )
            assertEquals("outbox-worker", claimed.authority.effect().leaseOwner)
            assertEquals(1, store.commitCount)
        } finally {
            releaseLoad.countDown()
            executor.shutdownNow()
        }
    }

    private fun reservedStart(): Scenario {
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
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"1".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${"2".repeat(64)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
        )
        val transition = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            initial,
            command,
            AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1),
            NOW,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        return Scenario(
            transition.transaction.authority,
            requireNotNull(transition.postCommitWork),
        )
    }

    private fun AndroidPlatformStateAuthority.effect(): AndroidHostCommandEffect =
        host.effectHistories.values.flatten().single()

    private fun claimCommit(
        current: AndroidPlatformStateAuthority,
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        leaseOwner: String,
        leaseUntilUnixMs: Long,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityCommit {
        val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = current.host,
            effectID = ticket.effectID,
            leaseOwner = leaseOwner,
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = nowUnixMs,
        )
        return AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = candidate.expectedVersion,
            expectedArtifactFence = candidate.expectedArtifactFence,
            authority = current.copy(
                host = candidate.next,
                dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
            ),
        )
    }

    private data class Scenario(
        val authority: AndroidPlatformStateAuthority,
        val ticket: AndroidPlatformStatePostCommitWorkTicket,
    )

    private class FakeStore(
        initial: AndroidPlatformStateAuthority,
    ) : AndroidPlatformStateStore {
        @Volatile
        private var current = initial

        @Volatile
        var loadAction: (() -> Unit)? = null

        @Volatile
        var commitEnteredAction: (() -> Unit)? = null

        var commitCount = 0
            private set

        override fun load(): AndroidPlatformStateAuthority {
            loadAction?.invoke()
            return current
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            commitEnteredAction?.invoke()
            val fence = AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
            if (
                candidate.expectedHostStateVersion != current.host.version ||
                candidate.expectedArtifactFence != fence
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            current = candidate.authority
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
        const val NOW = 1_735_689_600_000L
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
    }
}

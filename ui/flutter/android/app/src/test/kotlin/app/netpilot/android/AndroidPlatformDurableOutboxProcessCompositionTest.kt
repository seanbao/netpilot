package app.netpilot.android

import java.security.MessageDigest
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executor
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDurableOutboxProcessCompositionTest {
    @Test
    fun `one published graph shares scheduler provider boundary scan and successor wakes`() {
        val initial = nativeReadyAuthority()
        val store = FakeStore(initial)
        val repository = AndroidPlatformStateRepository(store)
        val executor = Executors.newSingleThreadExecutor()
        val handlerCalls = AtomicInteger()
        val recoveryArms = CopyOnWriteArrayList<AndroidPlatformDurableRecoveryWakeArmRequest>()
        val handled = CountDownLatch(1)
        val asyncFailures = CopyOnWriteArrayList<Throwable>()
        lateinit var successor: AndroidPlatformDurableOutboxSuccessorScheduler
        try {
            val process = AndroidPlatformDurableOutboxProcessComposition.compose(
                repository = repository,
                executor = executor,
                handlerFactory = AndroidPlatformDurableOutboxHandlerFactory { supplied, scheduler ->
                    assertSame(repository, supplied)
                    successor = scheduler
                    completeHandlers(
                        AndroidPlatformOutboxClaimHandler { claim, nowUnixMs ->
                            handlerCalls.incrementAndGet()
                            try {
                                assertEquals(initial.effect().effectID, claim.effectID)
                                assertEquals(NOW, nowUnixMs)
                                // The first wake token is drained before handler execution, so this
                                // successor hint must re-enter the exact same scheduler safely.
                                successor.schedule(initial.ticket())
                            } finally {
                                handled.countDown()
                            }
                        },
                    )
                },
                clock = { NOW },
                leaseOwner = LEASE_OWNER,
                claimLeasePolicy = AndroidPlatformOutboxClaimLeasePolicy.fixed(LEASE_DURATION_MS),
                recoveryWakeScheduler = AndroidPlatformDurableRecoveryWakeScheduler { request ->
                    recoveryArms += request
                },
                asyncFailureReporter = AndroidPlatformAsyncOutboxFailureReporter { _, failure ->
                    asyncFailures += failure
                },
            )

            assertSame(repository, process.providerBoundary.repository)
            assertSame(process.scheduler, process.providerBoundary.outboxScheduler)
            val bundle = process.providerBoundary.controlV1PlatformStateBundle(
                runtimeTunnelStatus = { tunnelRuntimeFixture() },
                nativeRuntimeConfirmed = { false },
                clock = { NOW },
            )
            assertTrue(bundle.mutations !== UnsupportedAndroidControlV1PlatformHostMutationOperations)
            assertTrue(bundle.queries !== UnsupportedAndroidControlV1HostCommandQueries)

            val scan = process.scanAndScheduleAtProcessStart()

            assertEquals(listOf(initial.ticket()), scan.readyTickets)
            assertEquals(listOf(initial.ticket()), scan.scheduledTickets)
            assertTrue(handled.await(5, TimeUnit.SECONDS))
            waitUntil { process.scheduler.pendingWakeCountForTests() == 0 }
            val executorBarrier = CountDownLatch(1)
            executor.execute { executorBarrier.countDown() }
            assertTrue(executorBarrier.await(5, TimeUnit.SECONDS))
            assertEquals(1, handlerCalls.get())
            assertEquals(
                listOf(
                    AndroidPlatformDurableRecoveryWakeArmRequest(
                        effectID = initial.effect().effectID,
                        kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                        nextAttempt = 1,
                        leaseUntilUnixMs = NOW + LEASE_DURATION_MS,
                    ),
                ),
                recoveryArms,
            )
            assertEquals(1, store.successfulCommits)
            assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect().state)
            assertTrue(asyncFailures.toString(), asyncFailures.isEmpty())
        } finally {
            executor.shutdownNow()
        }
    }

    @Test
    fun `missing one handler aborts publication and leaked successor remains closed`() {
        val initial = readyAuthority()
        val store = FakeStore(initial)
        val repository = AndroidPlatformStateRepository(store)
        lateinit var leaked: AndroidPlatformDurableOutboxSuccessorScheduler

        val failure = assertThrows(AndroidPlatformDurableOutboxCompositionException::class.java) {
            AndroidPlatformDurableOutboxProcessComposition.compose(
                repository = repository,
                executor = Executor { it.run() },
                handlerFactory = AndroidPlatformDurableOutboxHandlerFactory { _, scheduler ->
                    leaked = scheduler
                    completeHandlers(AndroidPlatformOutboxClaimHandler { _, _ -> }) -
                        AndroidHostCommandEffectKind.PublishNotification
                },
                clock = { NOW },
                leaseOwner = LEASE_OWNER,
                claimLeasePolicy = AndroidPlatformOutboxClaimLeasePolicy.fixed(LEASE_DURATION_MS),
            )
        }

        assertTrue(failure.message.orEmpty().contains("all-or-nothing"))
        assertEquals(0, store.loads)
        assertThrows(AndroidPlatformDurableOutboxNotPublishedException::class.java) {
            leaked.schedule(initial.ticket())
        }
        assertEquals(0, store.loads)
    }

    @Test
    fun `handler construction cannot synchronously submit work through an unpublished graph`() {
        val initial = readyAuthority()
        val store = FakeStore(initial)
        val repository = AndroidPlatformStateRepository(store)
        lateinit var leaked: AndroidPlatformDurableOutboxSuccessorScheduler

        assertThrows(AndroidPlatformDurableOutboxNotPublishedException::class.java) {
            AndroidPlatformDurableOutboxProcessComposition.compose(
                repository = repository,
                executor = Executor { it.run() },
                handlerFactory = AndroidPlatformDurableOutboxHandlerFactory { _, scheduler ->
                    leaked = scheduler
                    scheduler.schedule(initial.ticket())
                    completeHandlers(AndroidPlatformOutboxClaimHandler { _, _ -> })
                },
                clock = { NOW },
                leaseOwner = LEASE_OWNER,
                claimLeasePolicy = AndroidPlatformOutboxClaimLeasePolicy.fixed(LEASE_DURATION_MS),
            )
        }

        assertEquals(0, store.loads)
        assertThrows(AndroidPlatformDurableOutboxNotPublishedException::class.java) {
            leaked.schedule(initial.ticket())
        }
        assertEquals(0, store.loads)
    }

    @Test
    fun `late pump construction failure leaves the complete handler graph unpublished`() {
        val initial = readyAuthority()
        val store = FakeStore(initial)
        val repository = AndroidPlatformStateRepository(store)
        lateinit var leaked: AndroidPlatformDurableOutboxSuccessorScheduler

        val failure = assertThrows(AndroidPlatformDurableOutboxCompositionException::class.java) {
            AndroidPlatformDurableOutboxProcessComposition.compose(
                repository = repository,
                executor = Executor { it.run() },
                handlerFactory = AndroidPlatformDurableOutboxHandlerFactory { _, scheduler ->
                    leaked = scheduler
                    completeHandlers(AndroidPlatformOutboxClaimHandler { _, _ -> })
                },
                clock = { NOW },
                leaseOwner = "invalid lease owner",
                claimLeasePolicy = AndroidPlatformOutboxClaimLeasePolicy.fixed(LEASE_DURATION_MS),
            )
        }

        assertTrue(failure.cause is AndroidPlatformOutboxPumpException)
        assertThrows(AndroidPlatformDurableOutboxNotPublishedException::class.java) {
            leaked.schedule(initial.ticket())
        }
        assertEquals(0, store.loads)
    }

    @Test
    fun `direct executor is rejected before repository claim or external handler work`() {
        val initial = readyAuthority()
        val store = FakeStore(initial)
        val repository = AndroidPlatformStateRepository(store)
        val handlerCalls = AtomicInteger()
        val process = AndroidPlatformDurableOutboxProcessComposition.compose(
            repository = repository,
            executor = Executor { it.run() },
            handlerFactory = AndroidPlatformDurableOutboxHandlerFactory { _, _ ->
                completeHandlers(
                    AndroidPlatformOutboxClaimHandler { _, _ -> handlerCalls.incrementAndGet() },
                )
            },
            clock = { NOW },
            leaseOwner = LEASE_OWNER,
            claimLeasePolicy = AndroidPlatformOutboxClaimLeasePolicy.fixed(LEASE_DURATION_MS),
        )

        assertThrows(AndroidPlatformDurableOutboxSynchronousExecutionException::class.java) {
            process.scheduler.schedule(initial.ticket())
        }

        assertEquals(0, store.loads)
        assertEquals(0, store.successfulCommits)
        assertEquals(0, handlerCalls.get())
        assertEquals(0, process.scheduler.pendingWakeCountForTests())
    }

    private fun completeHandlers(
        handler: AndroidPlatformOutboxClaimHandler,
    ): Map<AndroidHostCommandEffectKind, AndroidPlatformOutboxClaimHandler> =
        AndroidHostCommandEffectKind.entries.associateWith { handler }

    private fun readyAuthority(): AndroidPlatformStateAuthority {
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
        val command = AndroidHostCommandRecord(
            ref = COMMAND_REF,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = COMMAND_REF.createdUnixMs,
            updatedUnixMs = COMMAND_REF.createdUnixMs,
            terminalUnixMs = null,
        )
        val candidate = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = initial.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = EFFECT_ID,
                kind = AndroidHostCommandEffectKind.PublishNotification,
            ),
            nowUnixMs = NOW - 500,
        )
        return initial.copy(host = candidate.next)
    }

    private fun AndroidPlatformStateAuthority.effect(): AndroidHostCommandEffect =
        host.effectHistories.values.flatten().single()

    private fun AndroidPlatformStateAuthority.ticket(): AndroidPlatformStatePostCommitWorkTicket {
        val effect = effect()
        return AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = host.version,
            commandRef = effect.commandRef,
            effectID = effect.effectID,
            kind = effect.kind,
        )
    }

    private fun nativeReadyAuthority(): AndroidPlatformStateAuthority {
        val coreVersion = AndroidCoreStateVersion("s1:${"9".repeat(32)}", 1)
        val config = "{}"
        val cursor = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("a".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 10,
        )
        val descriptor = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(sha256(config.toByteArray()), 2),
            provenance = AndroidTunnelArtifactProvenance(coreVersion, smartRouting = true),
        )
        val commandRef = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 2_000}:${NOW + 60_000}:${"a".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${sha256(config.toByteArray())}",
            createdUnixMs = NOW - 2_000,
            expiresUnixMs = NOW + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref = commandRef,
            canonicalPayload = config,
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = commandRef.createdUnixMs,
            updatedUnixMs = NOW - 2,
            terminalUnixMs = null,
            targetSession = cursor,
        )
        val effect = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:${"b".repeat(32)}",
            commandRef = commandRef,
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            desiredSession = cursor,
            desiredArtifact = descriptor,
            nowUnixMs = NOW - 2,
        )
        val history = listOf(effect)
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = VERSION,
                commands = mapOf(commandRef.logicalID to command),
                effectHistories = mapOf(commandRef.logicalID to history),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                    AndroidHostLifecycleOwner(command, history),
                    null,
                ),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.dispatchPrepared(
                    AndroidTunnelArtifactLifecycle.prepareStart(
                        AndroidTunnelArtifactLifecycle.empty(),
                        descriptor,
                    ),
                    cursor,
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Active,
                ref = cursor.ref,
                revision = cursor.revision,
                config = config,
                configHash = descriptor.sha256,
                configCoreStateVersion = coreVersion,
                profileID = "native-profile",
                smartRouting = true,
                clashPort = 39_100,
                updatedAt = cursor.updatedUnixMs,
                runtimeApply = AndroidRuntimeApplyOutcome.pending(coreVersion),
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun waitUntil(condition: () -> Boolean) {
        val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
        while (!condition()) {
            if (System.nanoTime() >= deadline) error("condition did not become true")
            Thread.yield()
        }
    }

    private class FakeStore(
        initial: AndroidPlatformStateAuthority,
    ) : AndroidPlatformStateStore {
        @Volatile
        var current = initial
            private set
        var loads = 0
            private set
        var successfulCommits = 0
            private set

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
            if (
                candidate.expectedHostStateVersion != current.host.version ||
                candidate.expectedArtifactFence != AndroidTunnelArtifactLifecycle.ownerFence(
                    current.host.artifactLifecycle,
                )
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            current = candidate.authority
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
        const val LEASE_DURATION_MS = 30_000L
        const val LEASE_OWNER = "android-process-outbox"
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)
        val COMMAND_REF = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 2_000}:${NOW + 60_000}:${"2".repeat(32)}",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = "sha256:${sha256("{}".toByteArray())}",
            createdUnixMs = NOW - 2_000,
            expiresUnixMs = NOW + 60_000,
        )
        val EFFECT_ID = "e1:${"3".repeat(32)}"

        fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
            .digest(bytes)
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
    }
}

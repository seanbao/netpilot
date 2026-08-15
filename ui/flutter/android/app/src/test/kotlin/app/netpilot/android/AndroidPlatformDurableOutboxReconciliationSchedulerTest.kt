package app.netpilot.android

import java.security.MessageDigest
import java.util.ArrayDeque
import java.util.concurrent.Executor
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDurableOutboxReconciliationSchedulerTest {
    @Test
    fun `process recovery keeps Ready scan separate and bounds delayed StillUnknown passes`() {
        val store = FakeStore(unknownNotificationAuthority())
        val executor = QueueExecutor()
        val timer = QueueTimer()
        val completed = mutableListOf<Int>()
        val exhausted = mutableListOf<Int>()
        val reconciler = AndroidPlatformDurableOutboxReconciler(
            repository = AndroidPlatformStateRepository(store),
            observer = AndroidPlatformNineKindOutboxAuthoritativeObserver(
                AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed(),
            ),
            resolver = AndroidPlatformPolicyOutboxAuthoritativeResolver(
                AndroidPlatformStateRepository(store),
            ),
            postCommitScheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler {},
        )
        val scheduler = AndroidPlatformDurableOutboxReconciliationScheduler(
            reconciler = reconciler,
            executor = executor,
            timer = timer,
            clock = { NOW },
            limits = AndroidPlatformOutboxReconciliationScheduleLimits(
                maxPassesPerProcessStart = 3,
                minimumDelayMs = 10,
                stillUnknownDelayMs = 100,
                maximumDelayMs = 1_000,
            ),
            reporter = AndroidPlatformOutboxReconciliationScheduleReporter { pass, report ->
                assertEquals(
                    listOf(AndroidPlatformOutboxReconciliationDisposition.StillUnknown),
                    report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
                )
                completed += pass
            },
            budgetReporter = AndroidPlatformOutboxReconciliationBudgetReporter { passes, _ ->
                exhausted += passes
            },
        )
        var readyScanCalls = 0
        val recovery = AndroidPlatformDurableOutboxProcessRecovery(
            readyScan = {
                readyScanCalls += 1
                emptyReadyScan(store.current.hostStateVersion)
            },
            reconciliation = scheduler,
        )

        val start = recovery.startAtProcessStart()
        val duplicate = recovery.startAtProcessStart()

        assertEquals(1, readyScanCalls)
        assertTrue(start.reconciliationScheduled)
        assertFalse(duplicate.reconciliationScheduled)
        assertEquals(start.readyScan, duplicate.readyScan)
        assertEquals(1, executor.size)
        assertTrue(timer.isEmpty())
        assertEquals(0, store.commitCount)

        executor.runNext()
        assertEquals(listOf(1), completed)
        assertEquals(listOf(100L), timer.delays)
        assertTrue(scheduler.delayedPassPendingForTests())

        timer.fireNext()
        assertEquals(1, executor.size)
        executor.runNext()
        assertEquals(listOf(1, 2), completed)
        assertEquals(listOf(200L), timer.delays)

        timer.fireNext()
        executor.runNext()
        assertEquals(listOf(1, 2, 3), completed)
        assertEquals(listOf(3), exhausted)
        assertTrue(timer.isEmpty())
        assertFalse(scheduler.delayedPassPendingForTests())
        assertEquals(0, store.commitCount)
        assertEquals(1, readyScanCalls)
    }

    @Test
    fun `close makes an already queued delayed rescan inert`() {
        val store = FakeStore(unknownNotificationAuthority())
        val executor = QueueExecutor()
        val timer = QueueTimer()
        val reconciler = AndroidPlatformDurableOutboxReconciler(
            repository = AndroidPlatformStateRepository(store),
            observer = AndroidPlatformNineKindOutboxAuthoritativeObserver(
                AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed(),
            ),
            resolver = AndroidPlatformPolicyOutboxAuthoritativeResolver(
                AndroidPlatformStateRepository(store),
            ),
            postCommitScheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler {},
        )
        val scheduler = AndroidPlatformDurableOutboxReconciliationScheduler(
            reconciler = reconciler,
            executor = executor,
            timer = timer,
            clock = { NOW },
            limits = AndroidPlatformOutboxReconciliationScheduleLimits(
                maxPassesPerProcessStart = 3,
                minimumDelayMs = 10,
                stillUnknownDelayMs = 100,
                maximumDelayMs = 1_000,
            ),
        )

        assertTrue(scheduler.startAtProcessStart())
        executor.runNext()
        assertTrue(scheduler.delayedPassPendingForTests())
        scheduler.close()
        scheduler.close()
        timer.fireNext()

        assertEquals(0, executor.size)
        assertFalse(scheduler.delayedPassPendingForTests())
        assertEquals(1, scheduler.completedPassesForTests())
    }

    @Test
    fun `active claim delayed pass waits for its earliest lease instead of treating it Ready`() {
        val active = claimedNotificationAuthority(leaseUntilUnixMs = NOW + 5_000).authority
        val store = FakeStore(active)
        val executor = QueueExecutor()
        val timer = QueueTimer()
        val reports = mutableListOf<AndroidPlatformOutboxReconciliationReport>()
        val reconciler = AndroidPlatformDurableOutboxReconciler(
            repository = AndroidPlatformStateRepository(store),
            observer = AndroidPlatformNineKindOutboxAuthoritativeObserver(
                AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed(),
            ),
            resolver = AndroidPlatformPolicyOutboxAuthoritativeResolver(
                AndroidPlatformStateRepository(store),
            ),
            postCommitScheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler {},
        )
        val scheduler = AndroidPlatformDurableOutboxReconciliationScheduler(
            reconciler = reconciler,
            executor = executor,
            timer = timer,
            clock = { NOW },
            limits = AndroidPlatformOutboxReconciliationScheduleLimits(
                maxPassesPerProcessStart = 2,
                minimumDelayMs = 10,
                stillUnknownDelayMs = 100,
                maximumDelayMs = 10_000,
            ),
            reporter = AndroidPlatformOutboxReconciliationScheduleReporter { _, report ->
                reports += report
            },
        )

        assertTrue(scheduler.startAtProcessStart())
        assertFalse(scheduler.startAtProcessStart())
        executor.runNext()

        assertEquals(1, reports.single().activeClaimCount)
        assertEquals(NOW + 5_000, reports.single().earliestActiveClaimLeaseUntilUnixMs)
        assertEquals(listOf(5_000L), timer.delays)
        assertEquals(0, store.commitCount)
    }

    @Test
    fun `synchronous executor is rejected before reconciliation can touch the Store`() {
        val store = FakeStore(unknownNotificationAuthority())
        val reconciler = AndroidPlatformDurableOutboxReconciler(
            repository = AndroidPlatformStateRepository(store),
            observer = AndroidPlatformNineKindOutboxAuthoritativeObserver(
                AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed(),
            ),
            resolver = AndroidPlatformPolicyOutboxAuthoritativeResolver(
                AndroidPlatformStateRepository(store),
            ),
            postCommitScheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler {},
        )
        val scheduler = AndroidPlatformDurableOutboxReconciliationScheduler(
            reconciler = reconciler,
            executor = Executor(Runnable::run),
            timer = QueueTimer(),
            clock = { NOW },
        )

        assertThrows(AndroidPlatformOutboxReconciliationScheduleException::class.java) {
            scheduler.startAtProcessStart()
        }
        assertEquals(0, store.loadCount)
        assertEquals(0, store.commitCount)
    }

    @Test
    fun `recoverNow scans Ready first then reconciles Claimed and Unknown once on caller`() {
        val mixed = readyAndExpiredClaimAuthority()
        val store = FakeStore(mixed)
        val repository = AndroidPlatformStateRepository(store)
        val order = mutableListOf<String>()
        val caller = Thread.currentThread()
        val ports = AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().copy(
            publishNotification = AndroidPlatformOutboxKindAuthoritativeObservationPort { request ->
                assertSame(caller, Thread.currentThread())
                order += "observe:${request.reason.name}"
                AndroidPlatformOutboxAuthoritativeObservation.StillUnknown(
                    externalWitnessID = "scheduler-test:notification",
                    detail = "notification outcome remains uncertain",
                )
            },
        )
        val reconciliation = productionReconciliation(repository, ports)

        val result = reconciliation.recoverNow {
            assertSame(caller, Thread.currentThread())
            order += "ready-scan"
            completeReadyScan(repository)
        }

        assertEquals(1, result.readyScan.readyTickets.size)
        assertEquals(1, result.readyScan.scheduledTickets.size)
        assertEquals(
            listOf(
                "ready-scan",
                "observe:ExpiredClaim",
                "observe:ResolveUnknown",
            ),
            order,
        )
        assertEquals(1, result.reconciliationReport.eligibleEffectCount)
        assertEquals(
            listOf(
                AndroidPlatformOutboxReconciliationDisposition.ExpiredToUnknown,
                AndroidPlatformOutboxReconciliationDisposition.StillUnknown,
            ),
            result.reconciliationReport.events.map(
                AndroidPlatformOutboxReconciliationEvent::disposition,
            ),
        )
        assertEquals(1, store.commitCount)
        // Ready scan and reconciliation share the same immutable process snapshot.
        assertEquals(1, store.loadCount)
    }

    @Test
    fun `recoverNow rebases one concurrent CAS and returns the exact committed report`() {
        val store = FakeStore(
            unknownNotificationAuthority(),
            conflictFirstCommit = true,
        )
        val repository = AndroidPlatformStateRepository(store)
        var observations = 0
        val ports = AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed().copy(
            publishNotification = AndroidPlatformOutboxKindAuthoritativeObservationPort {
                observations += 1
                AndroidPlatformOutboxAuthoritativeObservation.NotApplied(
                    externalWitnessID = "scheduler-test:not-applied-$observations",
                )
            },
        )
        val reconciliation = productionReconciliation(repository, ports)

        val result = reconciliation.recoverNow { completeReadyScan(repository) }

        assertFalse(result.reconciliationReport.aborted)
        assertEquals(2, result.reconciliationReport.authoritySnapshotCount)
        assertEquals(2, observations)
        assertEquals(2, store.commitCount)
        assertEquals(
            listOf(
                AndroidPlatformOutboxReconciliationDisposition.CasConflictRebased,
                AndroidPlatformOutboxReconciliationDisposition.ResolvedReady,
            ),
            result.reconciliationReport.events.map(
                AndroidPlatformOutboxReconciliationEvent::disposition,
            ),
        )
    }

    @Test
    fun `recoverNow fails closed after production reconciliation closes`() {
        val store = FakeStore(unknownNotificationAuthority())
        val reconciliation = productionReconciliation(AndroidPlatformStateRepository(store))
        var scanCalls = 0

        reconciliation.close()
        reconciliation.close()

        assertThrows(AndroidPlatformOutboxProcessReconciliationException::class.java) {
            reconciliation.recoverNow {
                scanCalls += 1
                emptyReadyScan(store.current.hostStateVersion)
            }
        }
        assertEquals(0, scanCalls)
        assertEquals(0, store.loadCount)
        assertEquals(0, store.commitCount)
    }

    @Test
    fun `custom process reconciliation without recoverNow fails closed before scanning`() {
        var scanCalls = 0
        val custom = object : AndroidPlatformOutboxProcessReconciliation {
            override fun startAtProcessStart(
                readyScan: () -> AndroidPlatformOutboxProcessStartScan,
            ) = AndroidPlatformOutboxProcessRecoveryStart(readyScan(), true)

            override fun close() = Unit
        }

        assertThrows(AndroidPlatformOutboxProcessReconciliationException::class.java) {
            custom.recoverNow {
                scanCalls += 1
                emptyReadyScan(VERSION)
            }
        }
        assertEquals(0, scanCalls)
    }

    private fun unknownNotificationAuthority(): AndroidPlatformStateAuthority {
        val claimed = claimedNotificationAuthority(leaseUntilUnixMs = NOW - 100)
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claimed.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
            ),
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = NOW - 50,
            externalWitnessID = "notification-ledger:expired",
            detail = "notification publication remains uncertain",
        )
        val candidate = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            aggregate = claimed.authority.host,
            effectID = claimed.claim.effectID,
            proof = proof,
            nowUnixMs = NOW - 50,
        )
        return claimed.authority.copy(host = candidate.next)
    }

    private fun readyAndExpiredClaimAuthority(): AndroidPlatformStateAuthority {
        val expiredClaim = claimedNotificationAuthority(leaseUntilUnixMs = NOW - 100).authority
        val ready = readyNotificationAuthority(nonce = '5')
        return expiredClaim.copy(
            host = expiredClaim.host.copy(
                commands = expiredClaim.host.commands + ready.authority.host.commands,
                effectHistories =
                    expiredClaim.host.effectHistories + ready.authority.host.effectHistories,
            ),
        )
    }

    private fun claimedNotificationAuthority(leaseUntilUnixMs: Long): Claimed {
        val ready = readyNotificationAuthority(nonce = '4')
        val claimTime = minOf(leaseUntilUnixMs - 1, NOW - 1_000)
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = ready.authority.host,
            effectID = ready.effect.effectID,
            leaseOwner = "scheduler-test",
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = claimTime,
        )
        return Claimed(ready.authority.copy(host = claimed.next), requireNotNull(claimed.claim))
    }

    private fun readyNotificationAuthority(nonce: Char): Ready {
        val initial = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = VERSION,
                tunnelSession = null,
                preferences = AndroidPlatformPreferences("zh-CN", true, 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 0,
            ),
        )
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 10_000}:${NOW + 60_000}:${nonce.toString().repeat(32)}",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray())}",
            createdUnixMs = NOW - 10_000,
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
        )
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = initial.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = effectID,
                kind = AndroidHostCommandEffectKind.PublishNotification,
            ),
            nowUnixMs = NOW - 9_000,
        )
        val authority = initial.copy(host = reserved.next)
        return Ready(
            authority = authority,
            effect = authority.host.effectHistories.getValue(ref.logicalID).single(),
        )
    }

    private fun completeReadyScan(
        repository: AndroidPlatformStateRepository,
    ): AndroidPlatformOutboxProcessStartScan {
        val authority = repository.snapshotAuthority()
        val tickets = authority.host.effectHistories.values.flatten()
            .filter { it.state == AndroidHostCommandEffectState.Ready }
            .map { effect ->
                AndroidPlatformStatePostCommitWorkTicket(
                    committedHostStateVersion = authority.hostStateVersion,
                    commandRef = effect.commandRef,
                    effectID = effect.effectID,
                    kind = effect.kind,
                )
            }
        return emptyReadyScan(authority.hostStateVersion).copy(
            readyTickets = tickets,
            scheduledTickets = tickets,
        )
    }

    private fun productionReconciliation(
        repository: AndroidPlatformStateRepository,
        ports: AndroidPlatformOutboxAuthoritativeObservationPorts =
            AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed(),
    ): AndroidPlatformDurableOutboxProductionReconciliation =
        AndroidPlatformDurableOutboxProductionReconciliation(
            repository = repository,
            observationPorts = ports,
            outboxScheduler = AndroidPlatformOutboxScheduler(
                AndroidPlatformOutboxClaimWorker { _, wakeDrained -> wakeDrained() },
            ),
            executor = QueueExecutor(),
            timer = QueueTimer(),
            clock = { NOW },
        )

    private fun emptyReadyScan(version: AndroidHostStateVersion) =
        AndroidPlatformOutboxProcessStartScan(
            scannedHostStateVersion = version,
            readyTickets = emptyList(),
            scheduledTickets = emptyList(),
            duplicatePendingTickets = emptyList(),
            activeClaims = emptyList(),
            reconciliationRequired = emptyList(),
            scheduleFailures = emptyList(),
        )

    private data class Claimed(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private data class Ready(
        val authority: AndroidPlatformStateAuthority,
        val effect: AndroidHostCommandEffect,
    )

    private class QueueExecutor : Executor {
        private val tasks = ArrayDeque<Runnable>()
        val size: Int
            get() = tasks.size

        override fun execute(command: Runnable) {
            tasks.addLast(command)
        }

        fun runNext() = tasks.removeFirst().run()
    }

    private class QueueTimer : AndroidPlatformDelayedOutboxTimer {
        private val callbacks = ArrayDeque<() -> Unit>()
        val delays = mutableListOf<Long>()

        override fun schedule(delayMs: Long, callback: () -> Unit) {
            delays += delayMs
            callbacks.addLast(callback)
        }

        fun fireNext() {
            delays.removeAt(0)
            callbacks.removeFirst().invoke()
        }

        fun isEmpty(): Boolean = callbacks.isEmpty()
    }

    private class FakeStore(
        initial: AndroidPlatformStateAuthority,
        private val conflictFirstCommit: Boolean = false,
    ) : AndroidPlatformStateStore {
        var current = initial
            private set
        var commitCount = 0
            private set
        var loadCount = 0
            private set
        private var conflictInjected = false

        override fun load(): AndroidPlatformStateAuthority {
            loadCount += 1
            return current
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            commitCount += 1
            if (conflictFirstCommit && !conflictInjected) {
                conflictInjected = true
                current = current.copy(
                    host = current.host.copy(
                        version = AndroidHostStateVersion(
                            current.hostStateVersion.lineage,
                            current.hostStateVersion.generation + 1,
                        ),
                    ),
                )
                return AndroidPlatformStateCommitResult.Conflict(current.hostStateVersion)
            }
            current = candidate.authority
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
        const val NOW = 1_735_689_600_000L
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)

        fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
            .digest(bytes)
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
    }
}

package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private data class TransactionFakeNetwork(val id: String)
private typealias TestUnderlayTransaction =
    AndroidUnderlayTransaction<Any, TransactionFakeNetwork>

class AndroidUnderlayTransactionTest {
    @Test
    fun `stale lease still withdraws routing context without invalidating its replacement`() {
        for (loss in listOf(false, true)) {
            val notifications = mutableListOf<Long?>()
            val fixture = Fixture(onBinding = { notifications += it?.networkRevision })
            fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
            val prior = checkNotNull(fixture.gate.current(fixture.owner))
            val otherLease = fixture.gate.publishCommitted(Any(), prior)
            fixture.effects.events.clear()
            notifications.clear()

            if (loss) fixture.transaction.lost(101)
            else fixture.transaction.observe(fixture.candidate(2, 202, "dns-b"))

            assertEquals(listOf<Long?>(null), notifications)
            assertTrue(fixture.gate.isCurrent(otherLease))
            assertEquals(AndroidUnderlayFailureKind.STALE_LEASE, fixture.transaction.snapshot().lastFailure?.kind)
            assertTrue(fixture.effects.events.isEmpty())
        }
    }

    @Test
    fun `withdrawing only the pending candidate during revocation renews the previous lease`() {
        lateinit var fixture: Fixture
        fixture = Fixture(onBinding = { key ->
            if (key == null) fixture.transaction.lost(202)
        })
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        val old = checkNotNull(fixture.gate.currentLease(fixture.owner))
        fixture.effects.events.clear()

        fixture.transaction.observe(fixture.candidate(2, 202, "dns-b"))

        assertFalse(fixture.gate.isCurrent(old))
        assertEquals(old.committed, fixture.gate.current(fixture.owner))
        assertTrue(fixture.transaction.snapshot().ready)
        assertTrue(fixture.effects.events.isEmpty())
    }

    @Test
    fun `reentrant stop during revocation cannot publish or clear again after stop`() {
        for (loss in listOf(false, true)) {
            lateinit var fixture: Fixture
            var stopping = false
            fixture = Fixture(onBinding = { key ->
                if (stopping && key == null) {
                    assertFalse(fixture.transaction.snapshot().ready)
                    assertNull(fixture.gate.current(fixture.owner))
                    fixture.transaction.stop()
                }
            })
            fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
            fixture.effects.events.clear()
            stopping = true

            if (loss) fixture.transaction.lost(101)
            else fixture.transaction.observe(fixture.candidate(2, 202, "dns-b"))

            assertEquals(AndroidUnderlayPhase.Stopped, fixture.transaction.snapshot().phase)
            assertEquals(listOf("clear"), fixture.effects.events)
            assertNull(fixture.gate.current(fixture.owner))
        }
    }

    @Test
    fun `a newer route committed by a revocation listener survives the outer transition`() {
        for (loss in listOf(false, true)) {
            lateinit var fixture: Fixture
            var replace = false
            fixture = Fixture(onBinding = { key ->
                if (replace && key == null) {
                    replace = false
                    fixture.transaction.observe(fixture.candidate(3, 303, "dns-c"))
                }
            })
            fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
            fixture.effects.events.clear()
            replace = true

            if (loss) fixture.transaction.lost(101)
            else fixture.transaction.observe(fixture.candidate(2, 202, "dns-b"))

            assertEquals(listOf("underlay:3:C", "dns:3:dns-c"), fixture.effects.events)
            assertEquals(3L, fixture.gate.current(fixture.owner)?.key?.networkRevision)
            assertTrue(fixture.transaction.snapshot().ready)
        }
    }

    @Test
    fun `A to B commits one exact tuple in underlay then DNS order`() {
        val fixture = Fixture()
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        fixture.effects.events.clear()

        fixture.transaction.observe(fixture.candidate(2, 202, "dns-b"))

        assertEquals(listOf("underlay:2:B", "dns:2:dns-b"), fixture.effects.events)
        val evidence = fixture.transaction.snapshot()
        assertTrue(evidence.ready)
        assertTrue(evidence.stable)
        assertEquals(2L, evidence.lastObservedNetworkRevision)
        assertEquals(2L, evidence.committedNetworkRevision)
        val ready = evidence.phase as AndroidUnderlayPhase.Ready
        assertEquals(202L, ready.committed.key.networkHandle)
        assertEquals(listOf("dns-b"), ready.committed.dnsServers)
    }

    @Test
    fun `DNS failure after B underlay restores A underlay and DNS before reporting A ready`() {
        lateinit var fixture: Fixture
        val socketVisibleRevisions = mutableListOf<Long?>()
        fixture = Fixture(
            onUnderlay = {
                socketVisibleRevisions += fixture.gate.current(fixture.owner)?.key?.networkRevision
            },
            onDns = {
                socketVisibleRevisions += fixture.gate.current(fixture.owner)?.key?.networkRevision
            },
        )
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        fixture.effects.events.clear()
        socketVisibleRevisions.clear()
        fixture.effects.failDnsRevision = 2

        fixture.transaction.observe(fixture.candidate(2, 202, "dns-b"))

        assertEquals(
            listOf(
                "underlay:2:B",
                "dns:2:dns-b",
                "underlay:1:A",
                "dns:1:dns-a",
            ),
            fixture.effects.events,
        )
        assertEquals(listOf(null, null, null, null), socketVisibleRevisions)
        val evidence = fixture.transaction.snapshot()
        assertTrue(evidence.ready)
        val ready = evidence.phase as AndroidUnderlayPhase.Ready
        assertEquals(1L, ready.committed.key.networkRevision)
        assertEquals(2L, ready.pending?.key?.networkRevision)
        assertEquals(AndroidUnderlayFailureKind.DNS_PUBLICATION_FAILED, evidence.lastFailure?.kind)
    }

    @Test
    fun `B underlay failure explicitly restores A tuple before bounded retry`() {
        val fixture = Fixture()
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        fixture.effects.events.clear()
        fixture.effects.failUnderlayRevision = 2

        fixture.transaction.observe(fixture.candidate(2, 202, "dns-b"))

        assertEquals(
            listOf(
                "underlay:2:B",
                "underlay:1:A",
                "dns:1:dns-a",
            ),
            fixture.effects.events,
        )
        val evidence = fixture.transaction.snapshot()
        assertTrue(evidence.ready)
        assertEquals(1L, evidence.committedNetworkRevision)
        assertEquals(2, evidence.retry?.attempt)
        assertEquals(AndroidUnderlayFailureKind.UNDERLAY_APPLY_FAILED, evidence.lastFailure?.kind)
    }

    @Test
    fun `first underlay failure clears outcome-uncertain physical side effects before retry`() {
        val fixture = Fixture()
        fixture.effects.failUnderlayRevision = 1

        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))

        assertEquals(listOf("underlay:1:A", "clear"), fixture.effects.events)
        assertFalse(fixture.transaction.snapshot().ready)
        assertEquals(2, fixture.transaction.snapshot().retry?.attempt)
        assertEquals(
            AndroidUnderlayFailureKind.UNDERLAY_APPLY_FAILED,
            fixture.transaction.snapshot().lastFailure?.kind,
        )
        assertNull(fixture.gate.current(fixture.owner))
    }

    @Test
    fun `first DNS failure clears applied underlay before retry`() {
        val fixture = Fixture()
        fixture.effects.failDnsRevision = 1

        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))

        assertEquals(
            listOf("underlay:1:A", "dns:1:dns-a", "clear"),
            fixture.effects.events,
        )
        assertFalse(fixture.transaction.snapshot().ready)
        assertEquals(
            AndroidUnderlayFailureKind.DNS_PUBLICATION_FAILED,
            fixture.transaction.snapshot().lastFailure?.kind,
        )
        assertNull(fixture.gate.current(fixture.owner))
    }

    @Test
    fun `empty DNS never switches underlay and newer complete revision cancels its retry`() {
        val fixture = Fixture()
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        fixture.effects.events.clear()

        fixture.transaction.observe(fixture.candidate(2, 202))
        val staleTask = fixture.scheduler.tasks.single()

        assertTrue(fixture.effects.events.isEmpty())
        assertTrue(fixture.transaction.snapshot().ready)
        assertEquals(1L, fixture.transaction.snapshot().committedNetworkRevision)

        fixture.transaction.observe(fixture.candidate(3, 303, "dns-c"))
        fixture.scheduler.run(staleTask)

        assertTrue(staleTask.cancelled)
        assertEquals(listOf("underlay:3:C", "dns:3:dns-c"), fixture.effects.events)
        assertEquals(3L, fixture.transaction.snapshot().committedNetworkRevision)
        assertEquals(3L, fixture.transaction.snapshot().lastObservedNetworkRevision)
    }

    @Test
    fun `lost or invalid committed network immediately revokes ready`() {
        listOf(
            AndroidUnderlayFailureKind.NETWORK_LOST to { tx: TestUnderlayTransaction ->
                tx.lost(101)
            },
            AndroidUnderlayFailureKind.NETWORK_INVALID to { tx: TestUnderlayTransaction ->
                tx.invalid(101)
            },
        ).forEach { (expected, invalidate) ->
            val fixture = Fixture()
            fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))

            invalidate(fixture.transaction)

            val evidence = fixture.transaction.snapshot()
            assertFalse(evidence.ready)
            assertNull(evidence.committedNetworkRevision)
            assertEquals(expected, evidence.lastFailure?.kind)
            val degraded = evidence.phase as AndroidUnderlayPhase.Degraded
            assertEquals(1L, degraded.lastCommitted?.key?.networkRevision)
            assertEquals("clear", fixture.effects.events.last())
        }
    }

    @Test
    fun `lost pending candidate cancels retry without revoking live committed route`() {
        val fixture = Fixture()
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        fixture.transaction.observe(fixture.candidate(2, 202))
        val retry = fixture.scheduler.tasks.single()

        fixture.transaction.lost(202)
        fixture.scheduler.run(retry)

        assertTrue(retry.cancelled)
        assertTrue(fixture.transaction.snapshot().ready)
        assertEquals(1L, fixture.transaction.snapshot().committedNetworkRevision)
        assertNull(fixture.transaction.snapshot().retry)
    }

    @Test
    fun `last observed revision advances independently and stale revision has no effects`() {
        val fixture = Fixture()
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        fixture.effects.failUnderlayRevision = 3
        fixture.effects.events.clear()
        fixture.transaction.observe(fixture.candidate(3, 303, "dns-c"))
        val eventCount = fixture.effects.events.size

        fixture.transaction.observe(fixture.candidate(2, 202, "dns-b"))

        val evidence = fixture.transaction.snapshot()
        assertEquals(3L, evidence.lastObservedNetworkRevision)
        assertEquals(1L, evidence.committedNetworkRevision)
        assertEquals(eventCount, fixture.effects.events.size)
    }

    @Test
    fun `foreign physical epoch and monitor generation are ignored before observation`() {
        val fixture = Fixture()
        val foreignEpoch = fixture.candidate(1, 101, "dns-a").copy(
            key = AndroidUnderlayKey(
                physicalEpoch = AndroidVpnPhysicalEpoch(99, 99),
                monitorGeneration = 7,
                networkRevision = 1,
                networkHandle = 101,
            ),
        )
        val foreignMonitor = fixture.candidate(2, 202, "dns-b").copy(
            key = AndroidUnderlayKey(
                physicalEpoch = EPOCH,
                monitorGeneration = 8,
                networkRevision = 2,
                networkHandle = 202,
            ),
        )

        fixture.transaction.observe(foreignEpoch)
        fixture.transaction.observe(foreignMonitor)

        val evidence = fixture.transaction.snapshot()
        assertEquals(0L, evidence.lastObservedNetworkRevision)
        assertNull(evidence.committedNetworkRevision)
        assertTrue(evidence.phase is AndroidUnderlayPhase.Idle)
        assertTrue(fixture.effects.events.isEmpty())
    }

    @Test
    fun `same-handle empty DNS exhausts bounded retry without switching the committed tuple`() {
        val fixture = Fixture(
            retryPolicy = AndroidUnderlayRetryPolicy(
                maxAttempts = 2,
                initialDelayMs = 10,
                maxDelayMs = 10,
                maxElapsedMs = 100,
            ),
        )
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        fixture.effects.events.clear()

        fixture.transaction.observe(fixture.candidate(2, 101))
        fixture.scheduler.runNext()

        val evidence = fixture.transaction.snapshot()
        assertTrue(evidence.ready)
        assertEquals(1L, evidence.committedNetworkRevision)
        assertNull(evidence.retry)
        assertEquals(AndroidUnderlayFailureKind.RETRY_EXHAUSTED, evidence.lastFailure?.kind)
        assertTrue(fixture.effects.events.isEmpty())
    }

    @Test
    fun `empty DNS retry exhausts at configured bound without sleeping`() {
        val fixture = Fixture(
            retryPolicy = AndroidUnderlayRetryPolicy(
                maxAttempts = 2,
                initialDelayMs = 10,
                maxDelayMs = 10,
                maxElapsedMs = 100,
            ),
        )
        fixture.transaction.observe(fixture.candidate(1, 101))
        assertEquals(2, fixture.transaction.snapshot().retry?.attempt)

        fixture.scheduler.runNext()

        val evidence = fixture.transaction.snapshot()
        assertFalse(evidence.ready)
        assertNull(evidence.retry)
        assertEquals(AndroidUnderlayFailureKind.RETRY_EXHAUSTED, evidence.lastFailure?.kind)
        assertTrue(evidence.phase is AndroidUnderlayPhase.Degraded)
        assertTrue(fixture.effects.events.isEmpty())
    }

    @Test
    fun `stop cancels queued retry and stale ticket cannot mutate stopped state`() {
        val fixture = Fixture()
        fixture.transaction.observe(fixture.candidate(1, 101))
        val retry = fixture.scheduler.tasks.single()

        fixture.transaction.stop()
        fixture.scheduler.run(retry)

        assertTrue(retry.cancelled)
        assertTrue(fixture.transaction.snapshot().phase is AndroidUnderlayPhase.Stopped)
        assertEquals(listOf("clear"), fixture.effects.events)
    }

    @Test
    fun `failed stop retains cleanup evidence and retries until clear succeeds`() {
        lateinit var fixture: Fixture
        val admittedDuringClear = mutableListOf<Boolean>()
        fixture = Fixture(
            onClear = {
                admittedDuringClear += fixture.gate.current(fixture.owner) != null
            },
        )
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        fixture.effects.events.clear()
        fixture.effects.clearResults +=
            Result.failure<Unit>(IllegalStateException("first clear failed"))
        fixture.effects.clearResults += Result.success(Unit)

        fixture.transaction.stop()

        val pending = fixture.transaction.snapshot()
        assertFalse(pending.ready)
        assertTrue(pending.stable)
        assertTrue(pending.cleanupPending)
        assertNull(pending.committedNetworkRevision)
        assertEquals(AndroidUnderlayFailureKind.ROUTE_CLEAR_FAILED, pending.lastFailure?.kind)
        val cleanup = pending.phase as AndroidUnderlayPhase.CleanupPending
        assertEquals(1L, cleanup.previous?.key?.networkRevision)
        assertEquals(AndroidUnderlayClearReason.STOP, cleanup.reason)
        assertNull(fixture.gate.current(fixture.owner))

        fixture.transaction.observe(fixture.candidate(2, 202, "dns-b"))
        assertEquals(listOf("clear"), fixture.effects.events)

        fixture.transaction.stop()
        fixture.transaction.stop()

        assertTrue(fixture.transaction.snapshot().phase is AndroidUnderlayPhase.Stopped)
        assertNull(fixture.transaction.snapshot().lastFailure)
        assertEquals(listOf("clear", "clear"), fixture.effects.events)
        assertEquals(listOf(false, false), admittedDuringClear)
    }

    @Test
    fun `persistent clear failure remains cleanup pending and every stop retries`() {
        val fixture = Fixture()
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        fixture.effects.events.clear()
        fixture.effects.failClear = true

        repeat(3) {
            fixture.transaction.stop()
        }

        val evidence = fixture.transaction.snapshot()
        assertTrue(evidence.stable)
        assertFalse(evidence.ready)
        assertTrue(evidence.cleanupPending)
        assertTrue(evidence.phase is AndroidUnderlayPhase.CleanupPending)
        assertEquals(AndroidUnderlayFailureKind.ROUTE_CLEAR_FAILED, evidence.lastFailure?.kind)
        assertEquals(listOf("clear", "clear", "clear"), fixture.effects.events)
        assertNull(fixture.gate.current(fixture.owner))
    }

    @Test
    fun `network invalidation clear failure blocks replacement until stop cleanup succeeds`() {
        val fixture = Fixture()
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        fixture.effects.events.clear()
        fixture.effects.clearResults +=
            Result.failure<Unit>(IllegalStateException("lost clear failed"))
        fixture.effects.clearResults += Result.success(Unit)

        fixture.transaction.lost(101)
        fixture.transaction.observe(fixture.candidate(2, 202, "dns-b"))

        val pending = fixture.transaction.snapshot()
        assertTrue(pending.phase is AndroidUnderlayPhase.CleanupPending)
        assertEquals(
            AndroidUnderlayClearReason.NETWORK_LOST,
            (pending.phase as AndroidUnderlayPhase.CleanupPending).reason,
        )
        assertEquals(listOf("clear"), fixture.effects.events)
        assertNull(fixture.gate.current(fixture.owner))

        fixture.transaction.stop()

        assertTrue(fixture.transaction.snapshot().phase is AndroidUnderlayPhase.Stopped)
        assertEquals(listOf("clear", "clear"), fixture.effects.events)
    }

    @Test
    fun `rollback failure becomes cleanup pending instead of retaining historical ready`() {
        val fixture = Fixture()
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        fixture.effects.events.clear()
        fixture.effects.failDnsRevision = 2
        fixture.effects.failUnderlayRevision = 1

        fixture.transaction.observe(fixture.candidate(2, 202, "dns-b"))

        val evidence = fixture.transaction.snapshot()
        assertFalse(evidence.ready)
        assertNull(evidence.committedNetworkRevision)
        assertEquals(AndroidUnderlayFailureKind.ROLLBACK_FAILED, evidence.lastFailure?.kind)
        val cleanup = evidence.phase as AndroidUnderlayPhase.CleanupPending
        assertEquals(1L, cleanup.previous?.key?.networkRevision)
        assertEquals(AndroidUnderlayClearReason.RECOVERY_FAILED, cleanup.reason)
        assertEquals(
            listOf("underlay:2:B", "dns:2:dns-b", "underlay:1:A"),
            fixture.effects.events,
        )
    }

    @Test
    fun `physical effects run outside state lock and expose an odd Applying snapshot`() {
        lateinit var fixture: Fixture
        var inEffect: AndroidUnderlayEvidence<TransactionFakeNetwork>? = null
        var routeVisibleInEffect: AndroidCommittedUnderlay<TransactionFakeNetwork>? = null
        fixture = Fixture(
            onUnderlay = {
                inEffect = fixture.transaction.snapshot()
                routeVisibleInEffect = fixture.gate.current(fixture.owner)
            },
            onDns = {
                inEffect = fixture.transaction.snapshot()
                routeVisibleInEffect = fixture.gate.current(fixture.owner)
            },
        )

        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))

        val observed = checkNotNull(inEffect)
        assertFalse(observed.stable)
        assertFalse(observed.ready)
        assertTrue(observed.phase is AndroidUnderlayPhase.Applying)
        assertTrue(fixture.transaction.snapshot().ready)
        assertNull(routeVisibleInEffect)
        assertEquals(1L, fixture.gate.current(fixture.owner)?.key?.networkRevision)
    }

    @Test
    fun `candidate B and compensating rollback stay socket-invisible after failed underlay`() {
        lateinit var fixture: Fixture
        val visibleRevisions = mutableListOf<Long?>()
        fixture = Fixture(
            onUnderlay = {
                visibleRevisions += fixture.gate.current(fixture.owner)?.key?.networkRevision
            },
        )
        fixture.transaction.observe(fixture.candidate(1, 101, "dns-a"))
        visibleRevisions.clear()
        fixture.effects.failUnderlayRevision = 2

        fixture.transaction.observe(fixture.candidate(2, 202, "dns-b"))

        assertEquals(listOf(null, null), visibleRevisions)
        assertEquals(1L, fixture.gate.current(fixture.owner)?.key?.networkRevision)
        assertEquals(1L, fixture.transaction.snapshot().committedNetworkRevision)
    }

    private class Fixture(
        retryPolicy: AndroidUnderlayRetryPolicy = AndroidUnderlayRetryPolicy(
            maxAttempts = 3,
            initialDelayMs = 10,
            maxDelayMs = 20,
            maxElapsedMs = 100,
        ),
        onUnderlay: () -> Unit = {},
        onDns: () -> Unit = {},
        onClear: () -> Unit = {},
        onBinding: (AndroidUnderlayKey?) -> Unit = {},
    ) {
        val owner = Any()
        val scheduler = FakeRetryScheduler()
        val effects = RecordingEffects(onUnderlay, onDns, onClear)
        val gate = AndroidAppliedRouteLeaseGate<Any, TransactionFakeNetwork>()
        private var now = 1_000L
        val transaction = AndroidUnderlayTransaction(
            owner = owner,
            physicalEpoch = EPOCH,
            monitorGeneration = 7,
            effects = effects,
            leaseGate = gate,
            serialExecutor = AndroidUnderlaySerialExecutor { it() },
            retryScheduler = scheduler,
            retryPolicy = retryPolicy,
            nowMs = { now },
            routeBindingChanged = onBinding,
        )

        fun candidate(
            revision: Long,
            handle: Long,
            vararg dns: String,
        ) = AndroidUnderlayCandidate(
            key = AndroidUnderlayKey(EPOCH, 7, revision, handle),
            network = TransactionFakeNetwork(
                when (handle) {
                    101L -> "A"
                    202L -> "B"
                    else -> "C"
                },
            ),
            dnsServers = dns.toList(),
        )
    }

    private class RecordingEffects(
        private val onUnderlay: () -> Unit,
        private val onDns: () -> Unit,
        private val onClear: () -> Unit,
    ) : AndroidUnderlayEffects<TransactionFakeNetwork> {
        val events = mutableListOf<String>()
        var failUnderlayRevision: Long? = null
        var failDnsRevision: Long? = null
        var failClear = false
        val clearResults = mutableListOf<Result<Unit>>()

        override fun setVpnUnderlay(
            key: AndroidUnderlayKey,
            network: TransactionFakeNetwork,
        ): Result<Unit> {
            events += "underlay:${key.networkRevision}:${network.id}"
            onUnderlay()
            return if (failUnderlayRevision == key.networkRevision) {
                Result.failure(IllegalStateException("underlay-${key.networkRevision}"))
            } else {
                Result.success(Unit)
            }
        }

        override fun publishMihomoDns(
            key: AndroidUnderlayKey,
            dnsServers: List<String>,
        ): Result<Unit> {
            events += "dns:${key.networkRevision}:${dnsServers.joinToString(",")}"
            onDns()
            return if (failDnsRevision == key.networkRevision) {
                Result.failure(IllegalStateException("dns-${key.networkRevision}"))
            } else {
                Result.success(Unit)
            }
        }

        override fun clearAppliedRoute(physicalEpoch: AndroidVpnPhysicalEpoch): Result<Unit> {
            events += "clear"
            onClear()
            if (clearResults.isNotEmpty()) {
                return clearResults.removeAt(0)
            }
            return if (failClear) {
                Result.failure(IllegalStateException("clear failed"))
            } else {
                Result.success(Unit)
            }
        }
    }

    private class FakeRetryScheduler : AndroidUnderlayRetryScheduler {
        val tasks = mutableListOf<Task>()

        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidUnderlayRetryCancellation {
            return Task(delayMs, action).also(tasks::add)
        }

        fun runNext() {
            tasks.firstOrNull { !it.completed }?.let(::run)
        }

        fun run(task: Task) {
            if (!task.completed) {
                task.completed = true
                if (!task.cancelled) task.action()
            }
        }

        class Task(
            val delayMs: Long,
            val action: () -> Unit,
        ) : AndroidUnderlayRetryCancellation {
            var cancelled = false
            var completed = false

            override fun cancel() {
                cancelled = true
            }
        }
    }

    private companion object {
        val EPOCH = AndroidVpnPhysicalEpoch(serviceGeneration = 3, tunGeneration = 5)
    }
}

class AndroidAppliedRouteLeaseGateTest {
    @Test
    fun `owner generation revision and handle mismatches fail closed`() {
        val gate = AndroidAppliedRouteLeaseGate<Any, TransactionFakeNetwork>()
        val owner = Any()
        val keyA = key(revision = 1, handle = 101)
        val leaseA = gate.publishCommitted(owner, committed(keyA, "A"))
        var uses = 0

        assertTrue(gate.use(leaseA) { uses += 1 } is AndroidAppliedRouteLeaseUse.Accepted)
        val newerKey = key(revision = 2, handle = 202)
        val newer = gate.publishCommitted(owner, committed(newerKey, "B"))
        assertTrue(gate.use(leaseA) { uses += 1 } is AndroidAppliedRouteLeaseUse.Rejected)
        assertFalse(gate.invalidate(leaseA))

        val foreignLease = AndroidAppliedRouteLease(Any(), newer.committed, newer.gateGeneration)
        val wrongRevision = newer.copy(
            committed = newer.committed.copy(
                key = newer.key.copy(networkRevision = 3),
            ),
        )
        val wrongHandle = newer.copy(
            committed = newer.committed.copy(
                key = newer.key.copy(networkHandle = 303),
            ),
        )
        // Matching revision and handle cannot authorize a substituted Network
        // or allow a copied lease to revoke the actual published instance.
        val differentNetwork = newer.copy(committed = committed(newerKey, "substituted"))
        listOf(foreignLease, wrongRevision, wrongHandle, differentNetwork, newer.copy()).forEach { stale ->
            assertFalse(gate.isCurrent(stale))
            assertTrue(gate.use(stale) { uses += 1 } is AndroidAppliedRouteLeaseUse.Rejected)
            assertFalse(gate.invalidate(stale))
        }
        assertEquals(1, uses)
        assertTrue(gate.isCurrent(newer))
        assertEquals(
            "B",
            (
                gate.useCurrent(owner, newerKey) { it.network.id }
                    as AndroidAppliedRouteLeaseUse.Accepted
                ).value,
        )
        assertTrue(
            gate.useCurrent(Any(), newerKey) { error("foreign owner") } is
                AndroidAppliedRouteLeaseUse.Rejected,
        )
    }

    @Test
    fun `invalidate waits for admitted use and no use starts after invalidation`() {
        val gate = AndroidAppliedRouteLeaseGate<Any, TransactionFakeNetwork>()
        val owner = Any()
        val routeKey = key(1, 101)
        val lease = gate.publishCommitted(owner, committed(routeKey, "A"))
        val useEntered = CountDownLatch(1)
        val releaseUse = CountDownLatch(1)
        val invalidated = CountDownLatch(1)
        val invalidationResult = AtomicBoolean()

        val useThread = Thread {
            gate.use(lease) {
                useEntered.countDown()
                assertTrue(releaseUse.await(5, TimeUnit.SECONDS))
            }
        }
        useThread.start()
        assertTrue(useEntered.await(5, TimeUnit.SECONDS))

        val invalidateThread = Thread {
            invalidationResult.set(gate.invalidate(lease))
            invalidated.countDown()
        }
        invalidateThread.start()
        assertFalse(invalidated.await(100, TimeUnit.MILLISECONDS))

        releaseUse.countDown()
        useThread.join(5_000)
        invalidateThread.join(5_000)

        assertFalse(useThread.isAlive)
        assertFalse(invalidateThread.isAlive)
        assertTrue(invalidationResult.get())
        assertTrue(gate.use(lease) { error("stale use") } is AndroidAppliedRouteLeaseUse.Rejected)
        assertNull(gate.current(owner))
    }

    private fun key(
        revision: Long,
        handle: Long,
    ) = AndroidUnderlayKey(
        physicalEpoch = AndroidVpnPhysicalEpoch(1, 1),
        monitorGeneration = 1,
        networkRevision = revision,
        networkHandle = handle,
    )

    private fun committed(
        key: AndroidUnderlayKey,
        id: String,
    ) = AndroidCommittedUnderlay(
        key = key,
        network = TransactionFakeNetwork(id),
        dnsServers = listOf("dns-${id.lowercase()}"),
        commitRevision = key.networkRevision,
    )
}

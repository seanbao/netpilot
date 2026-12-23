package app.netpilot.android

import java.io.FileDescriptor
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidExactSocketRouteBinderTest {
    @Test
    fun independentSocketsCanBindTogetherWhileDetachAndRevocationDrainEveryDescriptor() {
        val gate = AndroidAppliedRouteLeaseGate<Any, SocketNetwork>()
        val owner = Any()
        val network = SocketNetwork("wifi")
        val lease = gate.publishCommitted(owner, committed(network, revision = 1, handle = 101))
        val count = 8
        val entered = CountDownLatch(count)
        val release = CountDownLatch(1)
        val closing = CountDownLatch(2)
        val closed = AtomicInteger()
        val binder = AndroidExactSocketRouteBinder(
            leaseGate = gate,
            protectSocket = { true },
            duplicateSocket = { RecordingDuplicate(FileDescriptor()) { closed.incrementAndGet() } },
            bindSocket = { route, _ ->
                check(route === network)
                entered.countDown()
                check(release.await(6, TimeUnit.SECONDS))
            },
        )
        val pool = Executors.newFixedThreadPool(count + 2)
        val bridge = AndroidMihomoPlatformBridge
        bridge.attach(owner, binder.protectorForOwner(owner))
        try {
            val calls = (1..count).map { fd -> pool.submit<Boolean> { bridge.protectSocket(fd) } }
            assertTrue("independent binds serialized", entered.await(2, TimeUnit.SECONDS))
            assertEquals(count.toLong(), binder.exactSocketRouteTelemetrySnapshot().inFlightCount)
            val retire = pool.submit<Boolean> {
                closing.countDown()
                gate.invalidate(lease)
            }
            val detach = pool.submit {
                closing.countDown()
                bridge.detach(owner)
            }
            assertTrue(closing.await(2, TimeUnit.SECONDS))
            assertFalse(retire.isDone)
            assertFalse(detach.isDone)
            release.countDown()
            assertTrue(retire.get(3, TimeUnit.SECONDS))
            detach.get(3, TimeUnit.SECONDS)
            assertTrue(calls.all { it.get(3, TimeUnit.SECONDS) })
            assertEquals(count, closed.get())
            assertEquals(count.toLong(), binder.exactSocketRouteTelemetrySnapshot().successCount)
            assertEquals(0L, binder.exactSocketRouteTelemetrySnapshot().inFlightCount)
            assertFalse(bridge.protectSocket(15))
            assertFalse(binder.protectAndBind(lease, 16))
        } finally {
            release.countDown()
            bridge.detach(owner)
            pool.shutdownNow()
            assertTrue(pool.awaitTermination(3, TimeUnit.SECONDS))
        }
    }

    @Test
    fun exactLeaseProtectsThenDuplicatesBindsAndClosesOnlyDuplicate() {
        val gate = AndroidAppliedRouteLeaseGate<Any, SocketNetwork>()
        val owner = Any()
        val network = SocketNetwork("wifi")
        val lease = gate.publishCommitted(owner, committed(network, revision = 1, handle = 101))
        val events = mutableListOf<String>()
        val duplicateDescriptor = FileDescriptor()
        val binder = AndroidExactSocketRouteBinder(
            leaseGate = gate,
            protectSocket = { fd ->
                events += "protect:$fd"
                true
            },
            duplicateSocket = { fd ->
                events += "duplicate:$fd"
                RecordingDuplicate(duplicateDescriptor) {
                    events += "close-duplicate"
                }
            },
            bindSocket = { selected, descriptor ->
                assertTrue(selected === network)
                assertTrue(descriptor === duplicateDescriptor)
                events += "bind:${selected.id}"
            },
        )

        assertTrue(binder.protectAndBind(lease, 42))
        val protector = binder.protectorForOwner(owner)
        assertTrue(protector(43))
        assertEquals(
            listOf(
                "protect:42",
                "duplicate:42",
                "bind:wifi",
                "close-duplicate",
                "protect:43",
                "duplicate:43",
                "bind:wifi",
                "close-duplicate",
            ),
            events,
        )
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 2L,
                successCount = 2L,
            ),
            protector.exactSocketRouteTelemetrySnapshot(),
        )
    }

    @Test
    fun missingLeaseProtectRejectionAndDescriptorFailuresAllFailClosed() {
        val gate = AndroidAppliedRouteLeaseGate<Any, SocketNetwork>()
        val owner = Any()
        val lease = gate.publishCommitted(
            owner,
            committed(SocketNetwork("wifi"), revision = 1, handle = 101),
        )
        var protects = 0
        var duplicates = 0
        var binds = 0
        val rejected = AndroidExactSocketRouteBinder(
            leaseGate = gate,
            protectSocket = {
                protects += 1
                false
            },
            duplicateSocket = {
                duplicates += 1
                RecordingDuplicate(FileDescriptor()) {}
            },
            bindSocket = { _, _ -> binds += 1 },
        )

        assertFalse(rejected.protectAndBind(null, 40))
        assertFalse(rejected.protectAndBindCurrent(Any(), 40))
        assertFalse(rejected.protectAndBind(lease, -1))
        assertFalse(rejected.protectAndBind(lease, 41))
        assertEquals(1, protects)
        assertEquals(0, duplicates)
        assertEquals(0, binds)
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 4L,
                protectRejectedCount = 1L,
                staleLeaseRejectedCount = 2L,
                invalidFdCount = 1L,
            ),
            rejected.exactSocketRouteTelemetrySnapshot(),
        )

        val duplicateFailure = AndroidExactSocketRouteBinder(
            leaseGate = gate,
            protectSocket = { true },
            duplicateSocket = { error("dup failed") },
            bindSocket = { _, _ -> error("bind must not run") },
        )
        assertFalse(duplicateFailure.protectAndBind(lease, 42))
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 1L,
                bindOrDuplicateFailureCount = 1L,
            ),
            duplicateFailure.exactSocketRouteTelemetrySnapshot(),
        )

        var duplicateClosed = false
        val bindFailure = AndroidExactSocketRouteBinder(
            leaseGate = gate,
            protectSocket = { true },
            duplicateSocket = {
                RecordingDuplicate(FileDescriptor()) {
                    duplicateClosed = true
                }
            },
            bindSocket = { _, _ -> error("bind failed") },
        )
        assertFalse(bindFailure.protectAndBind(lease, 43))
        assertTrue(duplicateClosed)
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 1L,
                bindOrDuplicateFailureCount = 1L,
            ),
            bindFailure.exactSocketRouteTelemetrySnapshot(),
        )

        val protectFailure = AndroidExactSocketRouteBinder(
            leaseGate = gate,
            protectSocket = { error("protect failed") },
            duplicateSocket = { error("duplicate must not run") },
            bindSocket = { _, _ -> error("bind must not run") },
        )
        assertFalse(protectFailure.protectAndBind(lease, 44))
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 1L,
                protectRejectedCount = 1L,
            ),
            protectFailure.exactSocketRouteTelemetrySnapshot(),
        )
    }

    @Test
    fun ownerGenerationRevisionHandleAndInvalidationMismatchesNeverStartProtection() {
        val gate = AndroidAppliedRouteLeaseGate<Any, SocketNetwork>()
        val owner = Any()
        val original = gate.publishCommitted(
            owner,
            committed(SocketNetwork("wifi"), revision = 1, handle = 101),
        )
        var effects = 0
        val binder = AndroidExactSocketRouteBinder(
            leaseGate = gate,
            protectSocket = {
                effects += 1
                true
            },
            duplicateSocket = { RecordingDuplicate(FileDescriptor()) {} },
            bindSocket = { _, _ -> effects += 1 },
        )
        val foreignOwner = AndroidAppliedRouteLease(
            owner = Any(),
            committed = original.committed,
            gateGeneration = original.gateGeneration,
        )
        val wrongGeneration = original.copy(gateGeneration = original.gateGeneration + 1L)
        val wrongRevision = original.copy(
            committed = original.committed.copy(
                key = original.key.copy(networkRevision = 2L),
            ),
        )
        val wrongHandle = original.copy(
            committed = original.committed.copy(
                key = original.key.copy(networkHandle = 202L),
            ),
        )

        listOf(foreignOwner, wrongGeneration, wrongRevision, wrongHandle).forEach { stale ->
            assertFalse(binder.protectAndBind(stale, 44))
        }
        assertEquals(0, effects)

        assertTrue(gate.invalidate(original))
        assertFalse(binder.protectAndBind(original, 45))
        assertEquals(0, effects)
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 5L,
                staleLeaseRejectedCount = 5L,
            ),
            binder.exactSocketRouteTelemetrySnapshot(),
        )
    }

    @Test
    fun publishingNewRevisionRejectsOldLeaseAndBindsOnlyNewPhysicalNetwork() {
        val gate = AndroidAppliedRouteLeaseGate<Any, SocketNetwork>()
        val owner = Any()
        val oldLease = gate.publishCommitted(
            owner,
            committed(SocketNetwork("wifi"), revision = 1, handle = 101),
        )
        val newNetwork = SocketNetwork("cellular")
        val newLease = gate.publishCommitted(
            owner,
            committed(newNetwork, revision = 2, handle = 202),
        )
        val bound = mutableListOf<String>()
        val binder = AndroidExactSocketRouteBinder(
            leaseGate = gate,
            protectSocket = { true },
            duplicateSocket = { RecordingDuplicate(FileDescriptor()) {} },
            bindSocket = { network, _ -> bound += network.id },
        )

        assertFalse(binder.protectAndBind(oldLease, 46))
        assertTrue(binder.protectAndBind(newLease, 47))
        assertEquals(listOf("cellular"), bound)
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 2L,
                successCount = 1L,
                staleLeaseRejectedCount = 1L,
            ),
            binder.exactSocketRouteTelemetrySnapshot(),
        )
    }

    @Test
    fun invalidationWaitsForAdmittedProtectAndBindAndRejectsEveryLaterUse() {
        val gate = AndroidAppliedRouteLeaseGate<Any, SocketNetwork>()
        val owner = Any()
        val lease = gate.publishCommitted(
            owner,
            committed(SocketNetwork("wifi"), revision = 1, handle = 101),
        )
        val protectEntered = CountDownLatch(1)
        val releaseProtect = CountDownLatch(1)
        val invalidationFinished = CountDownLatch(1)
        val invalidated = AtomicBoolean()
        var effects = 0
        val binder = AndroidExactSocketRouteBinder(
            leaseGate = gate,
            protectSocket = {
                effects += 1
                protectEntered.countDown()
                assertTrue(releaseProtect.await(5, TimeUnit.SECONDS))
                true
            },
            duplicateSocket = {
                effects += 1
                RecordingDuplicate(FileDescriptor()) { effects += 1 }
            },
            bindSocket = { _, _ -> effects += 1 },
        )
        val routeResult = AtomicBoolean()
        val routeThread = Thread {
            routeResult.set(binder.protectAndBind(lease, 48))
        }.apply(Thread::start)
        assertTrue(protectEntered.await(5, TimeUnit.SECONDS))

        val invalidateThread = Thread {
            invalidated.set(gate.invalidate(lease))
            invalidationFinished.countDown()
        }.apply(Thread::start)
        assertFalse(invalidationFinished.await(100, TimeUnit.MILLISECONDS))

        releaseProtect.countDown()
        routeThread.join(5_000)
        invalidateThread.join(5_000)
        assertFalse(routeThread.isAlive)
        assertFalse(invalidateThread.isAlive)
        assertTrue(routeResult.get())
        assertTrue(invalidated.get())
        assertEquals(4, effects)

        assertFalse(binder.protectAndBind(lease, 49))
        assertEquals(4, effects)
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 2L,
                successCount = 1L,
                staleLeaseRejectedCount = 1L,
            ),
            binder.exactSocketRouteTelemetrySnapshot(),
        )
    }

    @Test
    fun telemetrySnapshotAccountsForConcurrentInFlightAttemptWithoutMixingOutcomes() {
        val gate = AndroidAppliedRouteLeaseGate<Any, SocketNetwork>()
        val owner = Any()
        val lease = gate.publishCommitted(
            owner,
            committed(SocketNetwork("wifi"), revision = 1, handle = 101),
        )
        val protectEntered = CountDownLatch(1)
        val releaseProtect = CountDownLatch(1)
        val binder = AndroidExactSocketRouteBinder(
            leaseGate = gate,
            protectSocket = {
                protectEntered.countDown()
                assertTrue(releaseProtect.await(5, TimeUnit.SECONDS))
                true
            },
            duplicateSocket = { RecordingDuplicate(FileDescriptor()) {} },
            bindSocket = { _, _ -> Unit },
        )
        val routeResult = AtomicBoolean()
        val routeThread = Thread {
            routeResult.set(binder.protectAndBind(lease, 50))
        }.apply(Thread::start)
        assertTrue(protectEntered.await(5, TimeUnit.SECONDS))

        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 1L,
                inFlightCount = 1L,
            ),
            binder.exactSocketRouteTelemetrySnapshot(),
        )

        releaseProtect.countDown()
        routeThread.join(5_000)
        assertFalse(routeThread.isAlive)
        assertTrue(routeResult.get())
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 1L,
                successCount = 1L,
            ),
            binder.exactSocketRouteTelemetrySnapshot(),
        )
    }

    private data class SocketNetwork(val id: String)

    private class RecordingDuplicate(
        override val fileDescriptor: FileDescriptor,
        private val onClose: () -> Unit,
    ) : AndroidDuplicatedSocketDescriptor {
        override fun close() {
            onClose()
        }
    }

    private fun committed(
        network: SocketNetwork,
        revision: Long,
        handle: Long,
    ) = AndroidCommittedUnderlay(
        key = AndroidUnderlayKey(
            physicalEpoch = AndroidVpnPhysicalEpoch(
                serviceGeneration = 1L,
                tunGeneration = 1L,
            ),
            monitorGeneration = 1L,
            networkRevision = revision,
            networkHandle = handle,
        ),
        network = network,
        dnsServers = listOf("192.0.2.53"),
        commitRevision = revision,
    )
}

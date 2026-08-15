package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference

class AndroidRuntimeMonitorConnectionOwnerTest {
    @Test
    fun `exact stop waits until its connection thread has really exited`() {
        val owner = owner()
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val ticket = admit(owner) {
            entered.countDown()
            assertTrue(release.await(5, TimeUnit.SECONDS))
        }
        assertTrue(entered.await(5, TimeUnit.SECONDS))
        val result = AtomicReference<AndroidRuntimeMonitorConnectionStopResult>()
        val stopped = CountDownLatch(1)

        Thread({
            result.set(owner.stop(ticket, 5_000L))
            stopped.countDown()
        }, "runtime-monitor-exact-stop-test").start()

        assertFalse(stopped.await(50, TimeUnit.MILLISECONDS))
        release.countDown()
        assertTrue(stopped.await(5, TimeUnit.SECONDS))
        assertEquals(AndroidRuntimeMonitorConnectionStopKind.Stopped, result.get().kind)
        assertNull(owner.snapshot().activeGeneration)
        assertFalse(owner.snapshot().processPoisoned)
    }

    @Test
    fun `completed task remains owned until exact join confirms thread exit`() {
        val owner = owner()
        val completed = CountDownLatch(1)
        val ticket = admit(owner) { completed.countDown() }
        assertTrue(completed.await(5, TimeUnit.SECONDS))

        awaitTaskCompletion(owner)
        val beforeJoin = owner.snapshot()
        assertEquals(ticket.generation, beforeJoin.activeGeneration)
        assertTrue(beforeJoin.taskCompleted)

        assertEquals(
            AndroidRuntimeMonitorConnectionStopKind.Stopped,
            owner.stop(ticket, 5_000L).kind,
        )
        assertNull(owner.snapshot().activeGeneration)
    }

    @Test
    fun `wrong generation cannot join or release the current owner`() {
        val owner = owner()
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val ticket = admit(owner) {
            entered.countDown()
            assertTrue(release.await(5, TimeUnit.SECONDS))
        }
        assertTrue(entered.await(5, TimeUnit.SECONDS))

        val stale = owner.stop(
            AndroidRuntimeMonitorConnectionTicket(ticket.generation + 1L),
            100L,
        )

        assertEquals(AndroidRuntimeMonitorConnectionStopKind.Stale, stale.kind)
        assertEquals(ticket.generation, owner.snapshot().activeGeneration)
        release.countDown()
        assertEquals(
            AndroidRuntimeMonitorConnectionStopKind.Stopped,
            owner.stop(ticket, 5_000L).kind,
        )
    }

    @Test
    fun `timeout poisons once and late completion can never reopen admission`() {
        val poison = mutableListOf<String>()
        val owner = owner(poison::add)
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val ticket = admit(owner) {
            entered.countDown()
            assertTrue(release.await(5, TimeUnit.SECONDS))
        }
        assertTrue(entered.await(5, TimeUnit.SECONDS))

        assertEquals(
            AndroidRuntimeMonitorConnectionStopKind.TimedOut,
            owner.stop(ticket, 20L).kind,
        )
        assertEquals(
            AndroidRuntimeMonitorConnectionStopKind.TimedOut,
            owner.stop(ticket, 20L).kind,
        )
        assertEquals(1, poison.size)
        assertTrue(owner.snapshot().processPoisoned)
        assertEquals(ticket.generation, owner.snapshot().activeGeneration)

        release.countDown()
        assertEquals(
            AndroidRuntimeMonitorConnectionStopKind.Stopped,
            owner.stop(ticket, 5_000L).kind,
        )
        assertNull(owner.snapshot().activeGeneration)
        assertTrue(owner.snapshot().processPoisoned)

        val ranLateGeneration = AtomicBoolean()
        val rejected = owner.launch({ true }) { ranLateGeneration.set(true) }
        assertTrue(rejected is AndroidRuntimeMonitorConnectionAdmission.Rejected)
        assertTrue((rejected as AndroidRuntimeMonitorConnectionAdmission.Rejected).processPoisoned)
        assertFalse(ranLateGeneration.get())
    }

    @Test
    fun `timeout process poison keeps durable owner-free checkpoint closed`() {
        val worker = AndroidTunnelNativeWorker()
        val owner = owner(worker::markRestartRequired)
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        var physicalProofs = 0
        val cancellation = worker.cancelOutstandingOperations("retiring Service")
        val ticket = admit(owner) {
            entered.countDown()
            assertTrue(release.await(5, TimeUnit.SECONDS))
        }
        try {
            assertTrue(entered.await(5, TimeUnit.SECONDS))

            assertEquals(
                AndroidRuntimeMonitorConnectionStopKind.TimedOut,
                owner.stop(ticket, 20L).kind,
            )

            assertTrue(worker.state().restartRequired)
            assertFalse(
                completeDurablePhysicalAbandonBarrier(
                    nativeWorker = worker,
                    cancellationGeneration = cancellation,
                    resourcesReleased = { true },
                    publishPhysicalAbandonProof = { physicalProofs += 1 },
                ),
            )
            assertEquals(0, physicalProofs)
        } finally {
            release.countDown()
            owner.stop(ticket, 5_000L)
            worker.shutdownNow()
        }
    }

    @Test
    fun `overlapping admission poisons instead of orphaning the old generation`() {
        val poison = mutableListOf<String>()
        val owner = owner(poison::add)
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val ticket = admit(owner) {
            entered.countDown()
            assertTrue(release.await(5, TimeUnit.SECONDS))
        }
        assertTrue(entered.await(5, TimeUnit.SECONDS))

        val rejected = owner.launch({ true }) {
            error("overlapping connection task must never run")
        }

        assertTrue(rejected is AndroidRuntimeMonitorConnectionAdmission.Rejected)
        assertTrue((rejected as AndroidRuntimeMonitorConnectionAdmission.Rejected).processPoisoned)
        assertEquals(1, poison.size)
        assertEquals(ticket.generation, owner.snapshot().activeGeneration)
        release.countDown()
        assertEquals(
            AndroidRuntimeMonitorConnectionStopKind.Stopped,
            owner.stop(ticket, 5_000L).kind,
        )
        assertTrue(owner.snapshot().processPoisoned)
    }

    @Test
    fun `ticket rejection proves task never started and next generation remains usable`() {
        val owner = owner()
        val ranRejectedTask = AtomicBoolean()

        val rejected = owner.launch({ false }) { ranRejectedTask.set(true) }

        assertTrue(rejected is AndroidRuntimeMonitorConnectionAdmission.Rejected)
        assertFalse((rejected as AndroidRuntimeMonitorConnectionAdmission.Rejected).processPoisoned)
        assertFalse(ranRejectedTask.get())
        assertNull(owner.snapshot().activeGeneration)

        val completed = CountDownLatch(1)
        val ticket = admit(owner) { completed.countDown() }
        assertEquals(2L, ticket.generation)
        assertTrue(completed.await(5, TimeUnit.SECONDS))
        assertEquals(
            AndroidRuntimeMonitorConnectionStopKind.Stopped,
            owner.stop(ticket, 5_000L).kind,
        )
    }

    @Test
    fun `thread creation failure has no owner and does not poison retry`() {
        val owner = AndroidRuntimeMonitorConnectionOwner(
            threadFactory = AndroidRuntimeMonitorConnectionThreadFactory { _, _ ->
                error("injected thread creation failure")
            },
            poisonProcess = { error("creation failure must not poison") },
        )

        val rejected = owner.launch({ true }) { error("must not run") }

        assertTrue(rejected is AndroidRuntimeMonitorConnectionAdmission.Rejected)
        assertFalse((rejected as AndroidRuntimeMonitorConnectionAdmission.Rejected).processPoisoned)
        assertNull(owner.snapshot().activeGeneration)
        assertFalse(owner.snapshot().processPoisoned)
    }

    private fun owner(
        poison: (String) -> Unit = { error("clean owner must not poison") },
    ) = AndroidRuntimeMonitorConnectionOwner(poisonProcess = poison)

    private fun admit(
        owner: AndroidRuntimeMonitorConnectionOwner,
        task: () -> Unit,
    ): AndroidRuntimeMonitorConnectionTicket {
        var published: AndroidRuntimeMonitorConnectionTicket? = null
        val admission = owner.launch(
            acceptTicket = { ticket ->
                published = ticket
                true
            },
            task = task,
        )
        assertTrue(admission is AndroidRuntimeMonitorConnectionAdmission.Admitted)
        val accepted = admission as AndroidRuntimeMonitorConnectionAdmission.Admitted
        assertEquals(accepted.ticket, published)
        return accepted.ticket
    }

    private fun awaitTaskCompletion(owner: AndroidRuntimeMonitorConnectionOwner) {
        val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
        while (!owner.snapshot().taskCompleted && System.nanoTime() < deadline) {
            Thread.yield()
        }
        assertTrue(owner.snapshot().taskCompleted)
    }
}

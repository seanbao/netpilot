package app.netpilot.android

import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidPlatformOutboxSchedulerTest {
    @Test
    fun exactPendingTicketProducesOneWakeAndNoEffectExecution() {
        val delivered = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val drains = mutableListOf<() -> Unit>()
        var externalEffectCalls = 0
        val scheduler = AndroidPlatformOutboxScheduler { ticket, drained ->
            delivered += ticket
            drains += drained
            // The scheduler exposes only a wake port; no effect executor is available here.
            externalEffectCalls += 0
        }

        val first = scheduler.schedule(TICKET)
        val duplicate = scheduler.schedule(TICKET.copy())

        assertEquals(AndroidPlatformOutboxWakeDisposition.Scheduled, first)
        assertEquals(AndroidPlatformOutboxWakeDisposition.DuplicatePending, duplicate)
        assertEquals(listOf(TICKET), delivered)
        assertEquals(0, externalEffectCalls)
        assertEquals(1, scheduler.pendingWakeCountForTests())

        drains.single().invoke()
        assertEquals(0, scheduler.pendingWakeCountForTests())
        assertEquals(AndroidPlatformOutboxWakeDisposition.Scheduled, scheduler.schedule(TICKET))
        assertEquals(2, delivered.size)
    }

    @Test
    fun concurrentDuplicateTicketsAreCoalesced() {
        val callerCount = 16
        val ready = CountDownLatch(callerCount)
        val start = CountDownLatch(1)
        val finished = CountDownLatch(callerCount)
        val wakeCalls = AtomicInteger()
        val workerEntered = CountDownLatch(1)
        val releaseWorker = CountDownLatch(1)
        val scheduler = AndroidPlatformOutboxScheduler { _, _ ->
            wakeCalls.incrementAndGet()
            workerEntered.countDown()
            releaseWorker.await()
        }
        val dispositions = CopyOnWriteArrayList<AndroidPlatformOutboxWakeDisposition>()
        val executor = Executors.newFixedThreadPool(callerCount)

        repeat(callerCount) {
            executor.execute {
                ready.countDown()
                start.await()
                dispositions += scheduler.schedule(TICKET)
                finished.countDown()
            }
        }
        assertTrue("callers did not become ready", ready.await(5, TimeUnit.SECONDS))
        start.countDown()
        assertTrue("worker was not entered", workerEntered.await(5, TimeUnit.SECONDS))
        releaseWorker.countDown()
        assertTrue("callers did not finish", finished.await(5, TimeUnit.SECONDS))
        executor.shutdownNow()

        assertEquals(1, wakeCalls.get())
        assertEquals(1, dispositions.count { it == AndroidPlatformOutboxWakeDisposition.Scheduled })
        assertEquals(
            callerCount - 1,
            dispositions.count { it == AndroidPlatformOutboxWakeDisposition.DuplicatePending },
        )
    }

    @Test
    fun failedWakeDeliveryClearsMarkerForRetry() {
        val calls = AtomicInteger()
        val scheduler = AndroidPlatformOutboxScheduler { ticket, drained ->
            assertSame(TICKET, ticket)
            if (calls.incrementAndGet() == 1) error("worker unavailable")
            drained()
        }

        val failure = assertThrows(IllegalStateException::class.java) {
            scheduler.schedule(TICKET)
        }
        val retry = scheduler.schedule(TICKET)

        assertEquals("worker unavailable", failure.message)
        assertEquals(AndroidPlatformOutboxWakeDisposition.Scheduled, retry)
        assertEquals(2, calls.get())
        assertEquals(0, scheduler.pendingWakeCountForTests())
    }

    @Test
    fun staleDrainCallbackCannotClearANewerWakeToken() {
        val drains = mutableListOf<() -> Unit>()
        val scheduler = AndroidPlatformOutboxScheduler { _, drained -> drains += drained }

        scheduler.schedule(TICKET)
        val staleDrain = drains.single()
        staleDrain()
        scheduler.schedule(TICKET)
        staleDrain()

        assertEquals(AndroidPlatformOutboxWakeDisposition.DuplicatePending, scheduler.schedule(TICKET))
        assertEquals(1, scheduler.pendingWakeCountForTests())

        drains.last().invoke()
        assertEquals(0, scheduler.pendingWakeCountForTests())
    }

    private companion object {
        val TICKET = AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = AndroidHostStateVersion(
                "h1:${"1".repeat(32)}",
                2,
            ),
            commandRef = AndroidHostCommandRef(
                logicalID = "m1:1:2:${"2".repeat(32)}",
                operation = AndroidHostCommandOperation.StartTunnel,
                payloadFingerprint = "sha256:${"3".repeat(64)}",
                createdUnixMs = 1,
                expiresUnixMs = 2,
            ),
            effectID = "e1:${"4".repeat(32)}",
            kind = AndroidHostCommandEffectKind.PrepareStartArtifact,
        )
    }
}

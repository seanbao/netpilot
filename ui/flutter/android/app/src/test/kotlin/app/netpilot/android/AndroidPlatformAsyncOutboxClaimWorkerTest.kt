package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executor
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformAsyncOutboxClaimWorkerTest {
    @Test
    fun `scheduler returns after submit while delegate drains exactly once asynchronously`() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val finished = CountDownLatch(1)
        val drains = AtomicInteger()
        val executor = java.util.concurrent.Executors.newSingleThreadExecutor()
        val async = AndroidPlatformAsyncOutboxClaimWorker(
            executor = executor,
            delegate = AndroidPlatformOutboxClaimWorker { _, drain ->
                entered.countDown()
                assertTrue(release.await(5, TimeUnit.SECONDS))
                drain()
                drain()
                finished.countDown()
            },
        )
        val scheduler = AndroidPlatformOutboxScheduler(async)

        assertEquals(AndroidPlatformOutboxWakeDisposition.Scheduled, scheduler.schedule(TICKET))
        assertTrue(entered.await(5, TimeUnit.SECONDS))
        assertEquals(1, scheduler.pendingWakeCountForTests())
        release.countDown()
        assertTrue(finished.await(5, TimeUnit.SECONDS))
        waitUntil { scheduler.pendingWakeCountForTests() == 0 }
        executor.shutdownNow()

        // The real scheduler callback is idempotent; this count proves the wrapper also fences it.
        AndroidPlatformAsyncOutboxClaimWorker(
            executor = Executor { it.run() },
            delegate = AndroidPlatformOutboxClaimWorker { _, drain ->
                drain()
                drain()
            },
        ).wakeForDurableClaim(TICKET) { drains.incrementAndGet() }
        assertEquals(1, drains.get())
    }

    @Test
    fun `delegate failure before drain releases token and is reported without escaping executor`() {
        val reported = CountDownLatch(1)
        val observed = mutableListOf<Throwable>()
        val executor = java.util.concurrent.Executors.newSingleThreadExecutor()
        val scheduler = AndroidPlatformOutboxScheduler(
            AndroidPlatformAsyncOutboxClaimWorker(
                executor = executor,
                delegate = AndroidPlatformOutboxClaimWorker { _, _ -> error("injected async failure") },
                failureReporter = AndroidPlatformAsyncOutboxFailureReporter { _, failure ->
                    observed += failure
                    reported.countDown()
                },
            ),
        )

        scheduler.schedule(TICKET)

        assertTrue(reported.await(5, TimeUnit.SECONDS))
        waitUntil { scheduler.pendingWakeCountForTests() == 0 }
        assertEquals("injected async failure", observed.single().message)
        executor.shutdownNow()
    }

    @Test
    fun `executor rejection propagates and scheduler clears pending wake for retry`() {
        val rejection = RejectedExecutionException("injected rejection")
        val scheduler = AndroidPlatformOutboxScheduler(
            AndroidPlatformAsyncOutboxClaimWorker(
                executor = Executor { throw rejection },
                delegate = AndroidPlatformOutboxClaimWorker { _, _ -> error("must not execute") },
            ),
        )

        val thrown = assertThrows(RejectedExecutionException::class.java) {
            scheduler.schedule(TICKET)
        }

        assertTrue(thrown === rejection)
        assertEquals(0, scheduler.pendingWakeCountForTests())
    }

    @Test
    fun `duplicate ticket is coalesced while asynchronous wake is pending`() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val executor = java.util.concurrent.Executors.newSingleThreadExecutor()
        val scheduler = AndroidPlatformOutboxScheduler(
            AndroidPlatformAsyncOutboxClaimWorker(
                executor = executor,
                delegate = AndroidPlatformOutboxClaimWorker { _, drain ->
                    entered.countDown()
                    assertTrue(release.await(5, TimeUnit.SECONDS))
                    drain()
                },
            ),
        )

        assertEquals(AndroidPlatformOutboxWakeDisposition.Scheduled, scheduler.schedule(TICKET))
        assertTrue(entered.await(5, TimeUnit.SECONDS))
        assertEquals(AndroidPlatformOutboxWakeDisposition.DuplicatePending, scheduler.schedule(TICKET))
        release.countDown()
        waitUntil { scheduler.pendingWakeCountForTests() == 0 }
        executor.shutdownNow()
    }

    private fun waitUntil(condition: () -> Boolean) {
        val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
        while (!condition()) {
            if (System.nanoTime() >= deadline) error("condition did not become true")
            Thread.yield()
        }
    }

    private companion object {
        val TICKET = AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1),
            commandRef = AndroidHostCommandRef(
                logicalID = "m1:1000:2000:${"2".repeat(32)}",
                operation = AndroidHostCommandOperation.UpdateUiPreferences,
                payloadFingerprint = "sha256:${"3".repeat(64)}",
                createdUnixMs = 1_000,
                expiresUnixMs = 2_000,
            ),
            effectID = "e1:${"4".repeat(32)}",
            kind = AndroidHostCommandEffectKind.PublishNotification,
        )
    }
}

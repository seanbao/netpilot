package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDelayedOutboxRetrySchedulerTest {
    @Test
    fun `exact duplicate retry is coalesced until one delayed durable wake fires`() {
        val timer = FakeTimer()
        val worker = RecordingWorker()
        val immediate = AndroidPlatformOutboxScheduler(worker)
        val scheduler = scheduler(timer, immediate)

        scheduler.schedule(TICKET, NOW + 250, rejectedAttempt = 2)
        scheduler.schedule(TICKET, NOW + 250, rejectedAttempt = 2)

        assertEquals(1, timer.tasks.size)
        assertEquals(1, scheduler.pendingRetryCountForTests())
        assertTrue(worker.tickets.isEmpty())

        timer.runSingle()

        assertEquals(listOf(TICKET), worker.tickets)
        assertEquals(0, scheduler.pendingRetryCountForTests())
        assertEquals(1, immediate.pendingWakeCountForTests())
        worker.drainSingle()
        assertEquals(0, immediate.pendingWakeCountForTests())
    }

    @Test
    fun `same effect attempt cannot be rebound to another ticket or deadline`() {
        val scheduler = scheduler(FakeTimer(), AndroidPlatformOutboxScheduler(RecordingWorker()))
        scheduler.schedule(TICKET, NOW + 250, rejectedAttempt = 1)

        assertThrows(AndroidPlatformDelayedOutboxRetryException::class.java) {
            scheduler.schedule(TICKET.copy(committedHostStateVersion = NEXT_VERSION), NOW + 250, 1)
        }
        assertThrows(AndroidPlatformDelayedOutboxRetryException::class.java) {
            scheduler.schedule(TICKET, NOW + 500, 1)
        }
        assertEquals(1, scheduler.pendingRetryCountForTests())
    }

    @Test
    fun `timer rejection removes only its unpublished token and keeps caller retryable`() {
        val rejected = IllegalStateException("timer closed")
        val timer = AndroidPlatformDelayedOutboxTimer { _, _ -> throw rejected }
        val scheduler = scheduler(timer, AndroidPlatformOutboxScheduler(RecordingWorker()))

        val failure = assertThrows(AndroidPlatformDelayedOutboxRetryException::class.java) {
            scheduler.schedule(TICKET, NOW + 250, 1)
        }

        assertSame(rejected, failure.cause)
        assertEquals(0, scheduler.pendingRetryCountForTests())
    }

    @Test
    fun `immediate scheduler failure is reported after timer token is drained`() {
        val timer = FakeTimer()
        val worker = RecordingWorker(failure = IllegalStateException("pump unavailable"))
        val reports = mutableListOf<Triple<AndroidPlatformStatePostCommitWorkTicket, Long, Throwable>>()
        val scheduler = AndroidPlatformDelayedOutboxRetryScheduler(
            timer = timer,
            immediateScheduler = AndroidPlatformDelayedOutboxImmediateScheduler(
                AndroidPlatformOutboxScheduler(worker)::schedule,
            ),
            clock = { NOW },
            reporter = AndroidPlatformDelayedOutboxRetryReporter { ticket, attempt, failure ->
                reports += Triple(ticket, attempt, failure)
            },
        )
        scheduler.schedule(TICKET, NOW + 250, 3)

        timer.runSingle()

        assertEquals(0, scheduler.pendingRetryCountForTests())
        assertEquals(1, reports.size)
        assertEquals(TICKET, reports.single().first)
        assertEquals(3L, reports.single().second)
        assertEquals("pump unavailable", reports.single().third.message)
    }

    @Test
    fun `elapsed deadline stays asynchronous while invalid retries fail before submission`() {
        val timer = FakeTimer()
        val scheduler = scheduler(timer, AndroidPlatformOutboxScheduler(RecordingWorker()))
        scheduler.schedule(TICKET, NOW - 1, 1)
        assertEquals(1L, timer.tasks.single().first)
        listOf<() -> Unit>(
            { scheduler.schedule(TICKET.copy(kind = AndroidHostCommandEffectKind.PrepareStartArtifact), NOW + 1, 1) },
            { scheduler.schedule(TICKET.copy(effectID = "e1:${"5".repeat(32)}"), 0, 1) },
            { scheduler.schedule(TICKET, NOW + 300_001, 1) },
            { scheduler.schedule(TICKET, NOW + 1, 0) },
        ).forEach { action ->
            assertThrows(AndroidPlatformDelayedOutboxRetryException::class.java) { action() }
        }
        assertEquals(1, timer.tasks.size)
        assertEquals(1, scheduler.pendingRetryCountForTests())
    }

    private fun scheduler(
        timer: AndroidPlatformDelayedOutboxTimer,
        immediate: AndroidPlatformOutboxScheduler,
    ) = AndroidPlatformDelayedOutboxRetryScheduler(
        timer,
        AndroidPlatformDelayedOutboxImmediateScheduler(immediate::schedule),
        clock = { NOW },
    )

    private class FakeTimer : AndroidPlatformDelayedOutboxTimer {
        val tasks = mutableListOf<Pair<Long, () -> Unit>>()

        override fun schedule(delayMs: Long, callback: () -> Unit) {
            tasks += delayMs to callback
        }

        fun runSingle() {
            val task = tasks.removeAt(0)
            assertTrue(task.first > 0)
            task.second()
        }
    }

    private class RecordingWorker(
        private val failure: Throwable? = null,
    ) : AndroidPlatformOutboxClaimWorker {
        val tickets = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        private val drains = ArrayDeque<() -> Unit>()

        override fun wakeForDurableClaim(
            ticket: AndroidPlatformStatePostCommitWorkTicket,
            wakeDrained: () -> Unit,
        ) {
            failure?.let { throw it }
            tickets += ticket
            drains += wakeDrained
        }

        fun drainSingle() = drains.removeFirst().invoke()
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 4)
        val NEXT_VERSION = AndroidHostStateVersion(VERSION.lineage, 5)
        val COMMAND_REF = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"2".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${"3".repeat(64)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        val TICKET = AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = VERSION,
            commandRef = COMMAND_REF,
            effectID = "e1:${"4".repeat(32)}",
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
        )
    }
}

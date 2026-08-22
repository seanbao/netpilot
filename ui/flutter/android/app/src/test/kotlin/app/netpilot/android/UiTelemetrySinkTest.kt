package app.netpilot.android

import java.util.Collections
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class UiTelemetrySinkTest {
    @Test
    fun `persistence rejects duplicate and out of order sequences`() {
        val diagnostics = diagnostics()

        assertEquals(
            UiTelemetryDisposition.Accepted,
            diagnostics.submitHeartbeat(heartbeat("s1", 2L, 2_000L)).disposition,
        )
        assertEquals(
            UiTelemetryDisposition.RejectedStaleSequence,
            diagnostics.submitHeartbeat(heartbeat("s1", 2L, 2_100L)).disposition,
        )
        assertEquals(
            UiTelemetryDisposition.RejectedStaleSequence,
            diagnostics.submitHeartbeat(heartbeat("s1", 1L, 2_200L)).disposition,
        )
        assertEquals(
            UiTelemetryDisposition.Accepted,
            diagnostics.submitHeartbeat(heartbeat("s1", 3L, 2_300L)).disposition,
        )
        val current = requireNotNull(diagnostics.snapshot().currentSession)
        assertEquals(3L, current.sequence)
        assertEquals(2L, current.heartbeatCount)
    }

    @Test
    fun `persisted end permanently fences late heartbeat until a newer session`() {
        val diagnostics = diagnostics()
        diagnostics.submitHeartbeat(heartbeat("old", 1L, 1_000L))

        val ended = diagnostics.submitSessionEnd(sessionEnd("old", 1L, 1_500L))
        val late = diagnostics.submitHeartbeat(heartbeat("old", 2L, 1_400L))

        assertEquals(UiTelemetryDisposition.Ended, ended.disposition)
        assertEquals(1L, ended.sequence)
        assertEquals(UiTelemetryDisposition.RejectedEnded, late.disposition)
        assertTrue(requireNotNull(diagnostics.snapshot().currentSession).cleanShutdown)

        val next = diagnostics.submitHeartbeat(heartbeat("new", 4L, 2_000L))
        assertEquals(UiTelemetryDisposition.Accepted, next.disposition)
        val current = requireNotNull(diagnostics.snapshot().currentSession)
        assertEquals("new", current.sessionId)
        assertFalse(current.cleanShutdown)
    }

    @Test
    fun `older session cannot replace a newer session even after it ended`() {
        val diagnostics = diagnostics()
        diagnostics.submitHeartbeat(heartbeat("old", 1L, 1_000L))
        diagnostics.submitSessionEnd(sessionEnd("old", 1L, 1_200L))
        diagnostics.submitHeartbeat(heartbeat("new", 1L, 2_000L))

        val stale = diagnostics.submitHeartbeat(heartbeat("old", 2L, 1_100L))

        assertEquals(UiTelemetryDisposition.RejectedEnded, stale.disposition)
        assertEquals("new", requireNotNull(diagnostics.snapshot().currentSession).sessionId)
    }

    @Test
    fun `lane coalesces only the pending heartbeat for the same session`() {
        val delegate = BlockingHeartbeatSink()
        val lane = CoalescingUiTelemetrySink(delegate)
        try {
            assertEquals(
                UiTelemetryDisposition.Accepted,
                lane.submitHeartbeat(heartbeat("s1", 1L, 1_000L)).disposition,
            )
            assertTrue(delegate.firstHeartbeatStarted.await(1, TimeUnit.SECONDS))
            assertEquals(
                UiTelemetryDisposition.Accepted,
                lane.submitHeartbeat(heartbeat("s1", 2L, 2_000L)).disposition,
            )
            assertEquals(
                UiTelemetryDisposition.Coalesced,
                lane.submitHeartbeat(heartbeat("s1", 3L, 3_000L)).disposition,
            )
            assertEquals(
                UiTelemetryDisposition.RejectedStaleSequence,
                lane.submitHeartbeat(heartbeat("s1", 2L, 2_500L)).disposition,
            )

            delegate.releaseHeartbeat.countDown()
            assertTrue(waitUntil { delegate.heartbeatSequences == listOf(1L, 3L) })
        } finally {
            lane.close()
        }

        assertEquals(listOf(1L, 3L), delegate.heartbeatSequences)
    }

    @Test
    fun `session end overtakes queued heartbeat and rejects concurrent late heartbeat`() {
        val delegate = BlockingHeartbeatSink()
        val lane = CoalescingUiTelemetrySink(delegate, endReceiptTimeoutMS = 50L)
        try {
            lane.submitHeartbeat(heartbeat("s1", 1L, 1_000L))
            assertTrue(delegate.firstHeartbeatStarted.await(1, TimeUnit.SECONDS))
            lane.submitHeartbeat(heartbeat("s1", 2L, 2_000L))

            val ending = lane.submitSessionEnd(sessionEnd("s1", 2L, 2_100L))
            assertEquals(UiTelemetryDisposition.Failed, ending.disposition)
            assertEquals(
                UiTelemetryDisposition.RejectedEnded,
                lane.submitHeartbeat(heartbeat("s1", 3L, 2_200L)).disposition,
            )
            delegate.releaseHeartbeat.countDown()

            assertTrue(delegate.endCompleted.await(1, TimeUnit.SECONDS))
            // The delegate latch precedes publication of the lane receipt. A
            // concurrent retry may join that same completion and return Ended.
            // Wait through the real receipt before asserting a completed replay.
            val settled = lane.submitSessionEnd(sessionEnd("s1", 2L, 2_300L))
            assertTrue(settled.disposition == UiTelemetryDisposition.Ended ||
                settled.disposition == UiTelemetryDisposition.AlreadyEnded)
            assertEquals(2L, settled.sequence)
            assertEquals(
                UiTelemetryDisposition.AlreadyEnded,
                lane.submitSessionEnd(sessionEnd("s1", 2L, 2_400L)).disposition,
            )
        } finally {
            delegate.releaseHeartbeat.countDown()
            lane.close()
        }

        assertEquals(listOf("heartbeat:1", "heartbeat:2", "end:2"), delegate.events)
    }

    @Test
    fun `blocked durable end times out but keeps fence and later retry converges`() {
        val delegate = BlockingEndSink()
        val lane = CoalescingUiTelemetrySink(delegate, endReceiptTimeoutMS = 50L)
        try {
            lane.submitHeartbeat(heartbeat("s1", 1L, 1_000L))
            val startedAt = System.nanoTime()
            val timedOut = lane.submitSessionEnd(sessionEnd("s1", 1L, 1_100L))
            val elapsedMS = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - startedAt)

            assertEquals(UiTelemetryDisposition.Failed, timedOut.disposition)
            assertTrue(timedOut.message.contains("timed out"))
            assertTrue(elapsedMS < 1_000L)
            assertEquals(
                UiTelemetryDisposition.RejectedEnded,
                lane.submitHeartbeat(heartbeat("s1", 2L, 1_200L)).disposition,
            )

            delegate.releaseEnd.countDown()
            assertTrue(waitUntil { delegate.endCompleted.count == 0L })
            val converged = lane.submitSessionEnd(sessionEnd("s1", 1L, 1_300L))
            assertTrue(converged.persisted)
            assertTrue(
                converged.disposition == UiTelemetryDisposition.Ended ||
                    converged.disposition == UiTelemetryDisposition.AlreadyEnded,
            )
            assertEquals(
                UiTelemetryDisposition.AlreadyEnded,
                lane.submitSessionEnd(sessionEnd("s1", 1L, 1_400L)).disposition,
            )
            assertEquals(listOf("heartbeat:1", "end:1"), delegate.events)
        } finally {
            delegate.releaseEnd.countDown()
            lane.close()
        }
    }

    @Test
    fun `commit failure keeps lane fence and same end retries to durable success`() {
        val prefs = FakeSharedPreferences()
        val diagnostics = FlutterHeartbeatDiagnostics(prefs, AndroidInputDiagnostics(prefs)) { 2_000L }
        val lane = CoalescingUiTelemetrySink(diagnostics)
        try {
            lane.submitHeartbeat(heartbeat("s1", 1L, 1_000L))
            prefs.commitSucceeds = false

            val failed = lane.submitSessionEnd(sessionEnd("s1", 1L, 1_100L))

            assertEquals(UiTelemetryDisposition.Failed, failed.disposition)
            assertFalse(requireNotNull(diagnostics.snapshot().currentSession).cleanShutdown)
            assertEquals(
                UiTelemetryDisposition.RejectedEnded,
                lane.submitHeartbeat(heartbeat("s1", 2L, 1_200L)).disposition,
            )

            prefs.commitSucceeds = true
            val retried = lane.submitSessionEnd(sessionEnd("s1", 1L, 1_300L))
            assertEquals(UiTelemetryDisposition.Ended, retried.disposition)
            assertTrue(requireNotNull(diagnostics.snapshot().currentSession).cleanShutdown)
        } finally {
            lane.close()
        }
    }

    @Test
    fun `persistence commit failure keeps its own volatile fence and permits exact end retry`() {
        val prefs = FakeSharedPreferences()
        val diagnostics = FlutterHeartbeatDiagnostics(prefs, AndroidInputDiagnostics(prefs)) { 2_000L }
        diagnostics.submitHeartbeat(heartbeat("s1", 1L, 1_000L))
        prefs.commitSucceeds = false

        val failed = diagnostics.submitSessionEnd(sessionEnd("s1", 1L, 1_100L))
        val late = diagnostics.submitHeartbeat(heartbeat("s1", 2L, 1_200L))

        assertEquals(UiTelemetryDisposition.Failed, failed.disposition)
        assertEquals(UiTelemetryDisposition.RejectedEnded, late.disposition)
        assertFalse(requireNotNull(diagnostics.snapshot().currentSession).cleanShutdown)

        prefs.commitSucceeds = true
        val retried = diagnostics.submitSessionEnd(sessionEnd("s1", 1L, 1_300L))
        assertEquals(UiTelemetryDisposition.Ended, retried.disposition)
        assertTrue(requireNotNull(diagnostics.snapshot().currentSession).cleanShutdown)
    }

    @Test
    fun `close completes a blocked end caller and rejects later submissions`() {
        val delegate = BlockingEndSink()
        val lane = CoalescingUiTelemetrySink(delegate, endReceiptTimeoutMS = 2_000L)
        val callers = Executors.newSingleThreadExecutor()
        try {
            lane.submitHeartbeat(heartbeat("s1", 1L, 1_000L))
            val ending = callers.submit<UiTelemetryReceipt> {
                lane.submitSessionEnd(sessionEnd("s1", 1L, 1_100L))
            }
            assertTrue(delegate.endStarted.await(1, TimeUnit.SECONDS))

            lane.close()

            assertEquals(UiTelemetryDisposition.Failed, ending.get(2, TimeUnit.SECONDS).disposition)
            assertEquals(
                UiTelemetryDisposition.RejectedClosed,
                lane.submitHeartbeat(heartbeat("s2", 1L, 2_000L)).disposition,
            )
        } finally {
            delegate.releaseEnd.countDown()
            callers.shutdownNow()
            lane.close()
        }
    }

    @Test
    fun `executor rejection completes end receipt instead of stranding caller`() {
        val rejectedOwner = AndroidActivityAsyncOwner(
            ownerName = "rejected-ui-telemetry-test",
            startTimeoutMs = 100L,
            runningTimeoutMs = 100L,
        ).apply { close() }
        val lane = CoalescingUiTelemetrySink(
            delegate = RecordingSink(),
            asyncOwner = rejectedOwner,
        )

        val receipt = lane.submitSessionEnd(sessionEnd("s1", 0L, 1_000L))

        assertEquals(UiTelemetryDisposition.Failed, receipt.disposition)
        assertEquals(
            UiTelemetryDisposition.RejectedClosed,
            lane.submitHeartbeat(heartbeat("s1", 1L, 1_100L)).disposition,
        )
        lane.close()
    }

    @Test
    fun `accepted never run delegate reaches terminal proof and poisons after bounded rotation`() {
        val execution = NeverStartingTelemetryExecutionPort()
        val owner = AndroidActivityAsyncOwner(
            ownerName = "ui-telemetry-never-started-test",
            startTimeoutMs = 20L,
            runningTimeoutMs = 200L,
            execution = execution,
        )
        val lane = CoalescingUiTelemetrySink(
            delegate = RecordingSink(),
            endReceiptTimeoutMS = 500L,
            asyncOwner = owner,
        )
        try {
            val receipt = lane.submitSessionEnd(sessionEnd("s1", 0L, 1_000L))

            assertEquals(UiTelemetryDisposition.Failed, receipt.disposition)
            assertTrue(receipt.message.contains("poisoned") || receipt.message.contains("terminal"))
            val snapshot = lane.snapshot()
            assertEquals(AndroidActivityAsyncOwnerState.Poisoned, snapshot.state)
            assertEquals(2L, snapshot.startTimeoutCount)
            assertEquals(1L, snapshot.laneRotationCount)
            assertEquals(1L, snapshot.laneExhaustionCount)
            assertEquals(2, execution.recoveries.get())
        } finally {
            lane.close()
        }
    }

    @Test
    fun `running delegate timeout releases end fences late result and uses replacement lane`() {
        val delegate = UninterruptibleEndSink()
        val owner = AndroidActivityAsyncOwner(
            ownerName = "ui-telemetry-running-timeout-test",
            startTimeoutMs = 200L,
            runningTimeoutMs = 30L,
        )
        val lane = CoalescingUiTelemetrySink(
            delegate = delegate,
            endReceiptTimeoutMS = 500L,
            asyncOwner = owner,
        )
        try {
            val receipt = lane.submitSessionEnd(sessionEnd("s1", 0L, 1_000L))

            assertTrue(delegate.endStarted.await(1, TimeUnit.SECONDS))
            assertEquals(UiTelemetryDisposition.Failed, receipt.disposition)
            assertTrue(receipt.message.contains("RunningDeadlineExceededOutcomeUnknown"))
            val snapshot = lane.snapshot()
            assertEquals(1L, snapshot.runningTimeoutCount)
            assertEquals(1L, snapshot.laneRotationCount)

            assertEquals(
                UiTelemetryDisposition.Accepted,
                lane.submitHeartbeat(heartbeat("s2", 1L, 2_000L)).disposition,
            )
            assertTrue(waitUntil { delegate.heartbeatSequences.contains(1L) })

            delegate.releaseEnd.countDown()
            assertTrue(waitUntil { lane.snapshot().lateCompletionCount == 1L })
        } finally {
            delegate.releaseEnd.countDown()
            lane.close()
        }
    }

    private fun diagnostics(): FlutterHeartbeatDiagnostics {
        val prefs = FakeSharedPreferences()
        return FlutterHeartbeatDiagnostics(prefs, AndroidInputDiagnostics(prefs)) { 10_000L }
    }

    private fun heartbeat(
        sessionID: String,
        sequence: Long,
        at: Long,
    ): UiHeartbeatRequest = UiHeartbeatRequest(
        clientTimeMS = at,
        sessionID = sessionID,
        sequence = sequence,
        lifecycle = "resumed",
        tunnelStatus = "running",
    )

    private fun sessionEnd(
        sessionID: String,
        sequence: Long,
        at: Long,
    ): UiSessionEndRequest = UiSessionEndRequest(
        clientTimeMS = at,
        sessionID = sessionID,
        lastSequence = sequence,
        lifecycle = "detached",
        tunnelStatus = "stopped",
        reason = "dispose",
    )

    private fun waitUntil(timeoutMS: Long = 1_000L, predicate: () -> Boolean): Boolean {
        val deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(timeoutMS)
        while (System.nanoTime() < deadline) {
            if (predicate()) return true
            Thread.yield()
        }
        return predicate()
    }

    private open class RecordingSink : UiTelemetrySink {
        val heartbeatSequences: MutableList<Long> = Collections.synchronizedList(mutableListOf())
        val events: MutableList<String> = Collections.synchronizedList(mutableListOf())

        override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt {
            heartbeatSequences += request.sequence
            events += "heartbeat:${request.sequence}"
            return UiTelemetryReceipt(
                request.sessionID,
                request.sequence,
                UiTelemetryDisposition.Persisted,
            )
        }

        override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt {
            events += "end:${request.lastSequence}"
            return UiTelemetryReceipt(
                request.sessionID,
                request.lastSequence,
                UiTelemetryDisposition.Ended,
            )
        }
    }

    private class BlockingHeartbeatSink : RecordingSink() {
        val firstHeartbeatStarted = CountDownLatch(1)
        val releaseHeartbeat = CountDownLatch(1)
        val endCompleted = CountDownLatch(1)

        override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt {
            if (request.sequence == 1L) {
                firstHeartbeatStarted.countDown()
                releaseHeartbeat.await(2, TimeUnit.SECONDS)
            }
            return super.submitHeartbeat(request)
        }

        override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt =
            try {
                super.submitSessionEnd(request)
            } finally {
                endCompleted.countDown()
            }
    }

    private class BlockingEndSink : RecordingSink() {
        val endStarted = CountDownLatch(1)
        val releaseEnd = CountDownLatch(1)
        val endCompleted = CountDownLatch(1)

        override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt {
            endStarted.countDown()
            val receipt = try {
                releaseEnd.await()
                super.submitSessionEnd(request)
            } finally {
                endCompleted.countDown()
            }
            return receipt
        }
    }

    private class UninterruptibleEndSink : RecordingSink() {
        val endStarted = CountDownLatch(1)
        val releaseEnd = CountDownLatch(1)

        override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt {
            endStarted.countDown()
            var interrupted = false
            while (true) {
                try {
                    releaseEnd.await()
                    break
                } catch (_: InterruptedException) {
                    interrupted = true
                }
            }
            if (interrupted) Thread.currentThread().interrupt()
            return super.submitSessionEnd(request)
        }
    }

    private class NeverStartingTelemetryExecutionPort : AndroidActivityAsyncExecutionPort {
        private val tasks = mutableListOf<AndroidBoundedAsyncTask>()
        val recoveries = AtomicInteger(0)

        override fun execute(task: AndroidBoundedAsyncTask) = synchronized(tasks) {
            tasks += task
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = synchronized(tasks) {
            tasks.remove(task)
        }

        override fun recoverAfterNeverStartedTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult =
            if (recoveries.incrementAndGet() == 1) {
                AndroidBoundedAsyncRecoveryResult.Rotated
            } else {
                AndroidBoundedAsyncRecoveryResult.Exhausted
            }

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.NotRunning

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = synchronized(tasks) {
            tasks.toList().also { tasks.clear() }
        }

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }
}

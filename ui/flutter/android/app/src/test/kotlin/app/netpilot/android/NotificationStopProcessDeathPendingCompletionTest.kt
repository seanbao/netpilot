package app.netpilot.android

import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Test

class NotificationStopProcessDeathPendingCompletionTest {
    @Test
    fun `failure reporter exception cannot block exact pending finish`() {
        val resultCalls = AtomicInteger()
        val finishCalls = AtomicInteger()
        val cancelCalls = AtomicInteger()
        val fallbackCalls = AtomicInteger()
        val completion = NotificationStopProcessDeathPendingCompletion(
            applyResult = { _, _ ->
                resultCalls.incrementAndGet()
                throw IllegalStateException("result channel failed")
            },
            finishPending = { finishCalls.incrementAndGet() },
            cancelAdmission = { cancelCalls.incrementAndGet() },
            reportFailure = { _, _ -> throw IllegalStateException("evidence write failed") },
            reportReporterFailure = { _, _ -> fallbackCalls.incrementAndGet() },
        )

        completion.applyAndFinish(true, "accepted")
        completion.applyAndFinish(false, "must-not-retry")

        assertEquals(1, resultCalls.get())
        assertEquals(1, cancelCalls.get())
        assertEquals(1, fallbackCalls.get())
        assertEquals(1, finishCalls.get())
    }
}

package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidUnderlayHandlerRetrySchedulerTest {
    @Test
    fun schedulesExactDelayAndExecutesTicketOnlyOnce() {
        val posted = mutableListOf<Pair<Runnable, Long>>()
        var executions = 0
        val scheduler = AndroidUnderlayHandlerRetryScheduler(
            postDelayed = { runnable, delay ->
                posted += runnable to delay
                true
            },
            removeCallbacks = {},
        )

        scheduler.schedule(125L) { executions += 1 }
        val (runnable, delay) = posted.single()
        runnable.run()
        runnable.run()

        assertEquals(125L, delay)
        assertEquals(1, executions)
    }

    @Test
    fun cancellationRemovesExactRunnableAndFencesLateDelivery() {
        val posted = mutableListOf<Runnable>()
        val removed = mutableListOf<Runnable>()
        var executions = 0
        val scheduler = AndroidUnderlayHandlerRetryScheduler(
            postDelayed = { runnable, _ ->
                posted += runnable
                true
            },
            removeCallbacks = removed::add,
        )

        val cancellation = scheduler.schedule(10L) { executions += 1 }
        cancellation.cancel()
        cancellation.cancel()
        posted.single().run()

        assertEquals(listOf(posted.single()), removed)
        assertEquals(0, executions)
    }

    @Test
    fun cancellationAfterExecutionDoesNotRemoveCompletedRunnable() {
        val posted = mutableListOf<Runnable>()
        val removed = mutableListOf<Runnable>()
        val scheduler = AndroidUnderlayHandlerRetryScheduler(
            postDelayed = { runnable, _ ->
                posted += runnable
                true
            },
            removeCallbacks = removed::add,
        )
        val cancellation = scheduler.schedule(0L) {}

        posted.single().run()
        cancellation.cancel()

        assertTrue(removed.isEmpty())
    }

    @Test
    fun rejectedOrNegativeTicketFailsClosed() {
        val scheduler = AndroidUnderlayHandlerRetryScheduler(
            postDelayed = { _, _ -> false },
            removeCallbacks = {},
        )

        assertThrows(IllegalArgumentException::class.java) {
            scheduler.schedule(-1L) {}
        }
        val rejection = assertThrows(IllegalStateException::class.java) {
            scheduler.schedule(1L) {}
        }
        assertEquals("underlay retry handler rejected its ticket", rejection.message)
    }
}

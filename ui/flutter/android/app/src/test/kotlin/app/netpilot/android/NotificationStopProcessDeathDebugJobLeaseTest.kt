package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class NotificationStopProcessDeathDebugJobLeaseTest {
    @Test
    fun `normal terminal calls jobFinished exactly once`() {
        val finishes = AtomicInteger()
        val lease = NotificationStopProcessDeathDebugJobLease(finishes::incrementAndGet)

        assertTrue(lease.activate())
        lease.finish()
        lease.finish()
        lease.stop()

        assertEquals(1, finishes.get())
    }

    @Test
    fun `framework stop consumes lease without calling jobFinished`() {
        val finishes = AtomicInteger()
        val lease = NotificationStopProcessDeathDebugJobLease(finishes::incrementAndGet)

        assertTrue(lease.activate())
        lease.stop()
        lease.finish()
        lease.stop()

        assertEquals(0, finishes.get())
    }

    @Test
    fun `synchronous completion before activation returns false without jobFinished`() {
        val finishes = AtomicInteger()
        val lease = NotificationStopProcessDeathDebugJobLease(finishes::incrementAndGet)

        lease.finish()

        assertFalse(lease.activate())
        lease.finish()
        assertEquals(0, finishes.get())
    }

    @Test
    fun `fast completion and activation race never completes framework before activation wins`() {
        repeat(64) {
            val finishes = AtomicInteger()
            val start = CountDownLatch(1)
            val activated = AtomicBoolean(false)
            val lease = NotificationStopProcessDeathDebugJobLease(finishes::incrementAndGet)
            val finish = Thread {
                start.await()
                lease.finish()
            }
            val activate = Thread {
                start.await()
                activated.set(lease.activate())
            }
            finish.start()
            activate.start()
            start.countDown()
            finish.join(TimeUnit.SECONDS.toMillis(1))
            activate.join(TimeUnit.SECONDS.toMillis(1))

            assertFalse(finish.isAlive)
            assertFalse(activate.isAlive)
            lease.finish()
            assertEquals(if (activated.get()) 1 else 0, finishes.get())
        }
    }
}

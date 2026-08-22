package app.netpilot.android

import android.os.Looper
import androidx.test.ext.junit.runners.AndroidJUnit4
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidPlatformOutboxThreadHandoffInstrumentedTest {
    @Test
    fun backgroundOutboxInvocationRunsCompletelyOnAndroidMainThread() {
        val completed = CountDownLatch(1)
        val observedLooper = AtomicReference<Looper?>()
        val failure = AtomicReference<Throwable?>()

        Thread({
            try {
                AndroidMainThreadOutboxHandoff().executeAndWait {
                    observedLooper.set(Looper.myLooper())
                }
            } catch (error: Throwable) {
                failure.set(error)
            } finally {
                completed.countDown()
            }
        }, "outbox-handoff-instrumented").start()

        assertTrue(completed.await(10, TimeUnit.SECONDS))
        assertNull(failure.get())
        assertSame(Looper.getMainLooper(), observedLooper.get())
    }

    @Test
    fun mainThreadDelegateFailureReturnsToTheBackgroundCaller() {
        val completed = CountDownLatch(1)
        val expected = IllegalStateException("permission launch rejected")
        val observed = AtomicReference<Throwable?>()

        Thread({
            try {
                AndroidMainThreadOutboxHandoff().executeAndWait { throw expected }
            } catch (error: Throwable) {
                observed.set(error)
            } finally {
                completed.countDown()
            }
        }, "outbox-handoff-failure-instrumented").start()

        assertTrue(completed.await(10, TimeUnit.SECONDS))
        assertSame(expected, observed.get())
    }
}

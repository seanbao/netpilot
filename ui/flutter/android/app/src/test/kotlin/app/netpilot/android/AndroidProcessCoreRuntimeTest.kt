package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidProcessCoreRuntimeTest {
    @Test
    fun activityAndServiceCallsShareOneProcessInitialization() {
        val createdFor = mutableListOf<String>()
        var initializationCount = 0
        val runtime = AndroidProcessCoreRuntime<String> { context ->
            createdFor += context
            AndroidCoreInitialization { initializationCount += 1 }
        }

        runtime.ensureInitialized("activity")
        runtime.ensureInitialized("vpn-service")

        assertEquals(listOf("activity"), createdFor)
        assertEquals(1, initializationCount)
    }

    @Test
    fun failedInitializationRetriesSameProcessOwner() {
        var factoryCount = 0
        var initializationCount = 0
        val runtime = AndroidProcessCoreRuntime<String> {
            factoryCount += 1
            AndroidCoreInitialization {
                initializationCount += 1
                if (initializationCount == 1) {
                    throw IllegalStateException("state unavailable")
                }
            }
        }

        val firstError = runCatching { runtime.ensureInitialized("vpn-service") }.exceptionOrNull()
        runtime.ensureInitialized("activity")

        assertEquals("state unavailable", firstError?.message)
        assertEquals(1, factoryCount)
        assertEquals(2, initializationCount)
    }

    @Test
    fun concurrentCallersInitializeExactlyOnce() {
        val callerCount = 16
        val ready = CountDownLatch(callerCount)
        val start = CountDownLatch(1)
        val finished = CountDownLatch(callerCount)
        val factoryCount = AtomicInteger()
        val initializationCount = AtomicInteger()
        val runtime = AndroidProcessCoreRuntime<String> {
            factoryCount.incrementAndGet()
            AndroidCoreInitialization {
                initializationCount.incrementAndGet()
                Thread.sleep(10)
            }
        }
        val executor = Executors.newFixedThreadPool(callerCount)

        repeat(callerCount) { index ->
            executor.execute {
                ready.countDown()
                start.await()
                runtime.ensureInitialized("caller-$index")
                finished.countDown()
            }
        }
        assertTrue("callers did not become ready", ready.await(5, TimeUnit.SECONDS))
        start.countDown()
        assertTrue("callers did not finish", finished.await(5, TimeUnit.SECONDS))
        executor.shutdownNow()

        assertEquals(1, factoryCount.get())
        assertEquals(1, initializationCount.get())
    }
}

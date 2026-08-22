package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPhysicalNetworkGenerationTest {
    @Test
    fun independentOwnersSharingAllocatorNeverReuseGeneration() {
        val allocator = AndroidPhysicalNetworkGenerationAllocator()
        val firstOwner = allocator::next
        val replacementOwner = allocator::next

        assertEquals(1L, firstOwner())
        assertEquals(2L, replacementOwner())
        assertEquals(3L, firstOwner())
        assertEquals(4L, replacementOwner())
    }

    @Test
    fun concurrentAllocationsAreUniquePositiveAndContiguous() {
        val allocator = AndroidPhysicalNetworkGenerationAllocator()
        val workers = 8
        val allocationsPerWorker = 128
        val start = CountDownLatch(1)
        val executor = Executors.newFixedThreadPool(workers)
        try {
            val results = List(workers) {
                executor.submit<List<Long>> {
                    check(start.await(5L, TimeUnit.SECONDS))
                    List(allocationsPerWorker) { allocator.next() }
                }
            }
            start.countDown()
            val generations = results.flatMap { it.get(5L, TimeUnit.SECONDS) }

            assertEquals(workers * allocationsPerWorker, generations.size)
            assertEquals(generations.size, generations.toSet().size)
            assertEquals((1L..generations.size.toLong()).toSet(), generations.toSet())
            assertTrue(generations.all { it > 0L })
        } finally {
            start.countDown()
            executor.shutdownNow()
            assertTrue(executor.awaitTermination(5L, TimeUnit.SECONDS))
        }
    }

    @Test
    fun exhaustionNeverWrapsOrReusesLastGeneration() {
        val allocator = AndroidPhysicalNetworkGenerationAllocator(Long.MAX_VALUE - 1L)
        assertEquals(Long.MAX_VALUE, allocator.next())

        repeat(2) {
            val failure = assertThrows(IllegalStateException::class.java) { allocator.next() }
            assertTrue(failure.message.orEmpty().contains("generation exhausted"))
        }
    }

    @Test
    fun negativeInitialGenerationIsRejected() {
        assertThrows(IllegalArgumentException::class.java) {
            AndroidPhysicalNetworkGenerationAllocator(-1L)
        }
    }
}

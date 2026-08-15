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

class AndroidTunnelNativeWorkerTest {
    @Test
    fun queuedAcceptedOperationPreventsQuiescenceUntilItRunsAndFinishes() {
        val operations = Executors.newSingleThreadExecutor()
        val worker = AndroidTunnelNativeWorker(operations)
        val releaseExecutorBlocker = CountDownLatch(1)
        val blockerFinished = CountDownLatch(1)
        val operationEntered = CountDownLatch(1)
        val releaseOperation = CountDownLatch(1)
        val operationFinished = CountDownLatch(1)
        try {
            operations.execute {
                try {
                    assertTrue(releaseExecutorBlocker.await(5, TimeUnit.SECONDS))
                } finally {
                    blockerFinished.countDown()
                }
            }
            assertTrue(worker.dispatchOperation("queued") {
                operationEntered.countDown()
                assertTrue(releaseOperation.await(5, TimeUnit.SECONDS))
                operationFinished.countDown()
            })

            assertEquals(1, worker.state().acceptedOperationCount)
            assertFalse(worker.state().operationActive)
            assertFalse(worker.awaitOperationQuiescence(25))

            releaseExecutorBlocker.countDown()
            assertTrue(blockerFinished.await(5, TimeUnit.SECONDS))
            assertTrue(operationEntered.await(5, TimeUnit.SECONDS))
            assertTrue(worker.state().operationActive)
            assertEquals(1, worker.state().acceptedOperationCount)
            assertFalse(worker.awaitOperationQuiescence(25))

            releaseOperation.countDown()
            assertTrue(operationFinished.await(5, TimeUnit.SECONDS))
            assertTrue(worker.awaitOperationQuiescence(5_000))
            assertFalse(worker.state().operationActive)
            assertEquals(0, worker.state().acceptedOperationCount)
        } finally {
            releaseExecutorBlocker.countDown()
            releaseOperation.countDown()
            worker.shutdownNow()
        }
    }

    @Test
    fun rejectedSubmissionReleasesItsAcceptedCountExactlyOnce() {
        val operations = Executors.newSingleThreadExecutor()
        val failures = mutableListOf<String>()
        val worker = AndroidTunnelNativeWorker(
            operations,
            reportFailure = { name, _ -> failures += name },
        )
        try {
            operations.shutdownNow()

            assertFalse(worker.dispatchOperation("rejected") {})
            assertTrue(worker.awaitOperationQuiescence(100))
            assertEquals(0, worker.state().acceptedOperationCount)
            assertEquals(listOf("operation:rejected"), failures)
        } finally {
            worker.shutdownNow()
        }
    }

    @Test
    fun operationExceptionReleasesItsAcceptedCountExactlyOnce() {
        val operations = Executors.newSingleThreadExecutor()
        val failureObserved = CountDownLatch(1)
        val failures = Collections.synchronizedList(mutableListOf<String>())
        val worker = AndroidTunnelNativeWorker(
            operations,
            reportFailure = { name, _ ->
                failures += name
                failureObserved.countDown()
            },
        )
        try {
            assertTrue(worker.dispatchOperation("throws") {
                throw IllegalStateException("native failure")
            })

            assertTrue(failureObserved.await(5, TimeUnit.SECONDS))
            assertTrue(worker.awaitOperationQuiescence(5_000))
            assertEquals(0, worker.state().acceptedOperationCount)
            assertEquals(listOf("operation:throws"), failures)
        } finally {
            worker.shutdownNow()
        }
    }

    @Test
    fun shutdownDiscardsQueuedWorkButCountsAnIgnoringActiveCallUntilLateCompletion() {
        val operations = Executors.newSingleThreadExecutor()
        val failures = mutableListOf<String>()
        val worker = AndroidTunnelNativeWorker(
            operations,
            reportFailure = { name, _ -> failures += name },
        )
        val activeEntered = CountDownLatch(1)
        val releaseActive = CountDownLatch(1)
        val activeFinished = CountDownLatch(1)
        val queuedRan = CountDownLatch(1)
        try {
            assertTrue(worker.dispatchOperation("active") {
                activeEntered.countDown()
                while (true) {
                    try {
                        if (releaseActive.await(5, TimeUnit.SECONDS)) break
                    } catch (_: InterruptedException) {
                        // Model a native call that ignores shutdown interruption and returns later.
                    }
                }
                activeFinished.countDown()
            })
            assertTrue(activeEntered.await(5, TimeUnit.SECONDS))
            assertTrue(worker.dispatchOperation("queued") { queuedRan.countDown() })
            assertEquals(2, worker.state().acceptedOperationCount)

            worker.shutdownNow()

            assertTrue(worker.state().shutdown)
            assertEquals(1, worker.state().acceptedOperationCount)
            assertFalse(worker.awaitOperationQuiescence(25))
            assertFalse(queuedRan.await(100, TimeUnit.MILLISECONDS))
            assertFalse(worker.dispatchOperation("after-shutdown") {})

            releaseActive.countDown()
            assertTrue(activeFinished.await(5, TimeUnit.SECONDS))
            assertTrue(worker.awaitOperationQuiescence(5_000))
            assertEquals(0, worker.state().acceptedOperationCount)
            assertEquals(listOf("operation:after-shutdown"), failures)
        } finally {
            releaseActive.countDown()
            worker.shutdownNow()
        }
    }

    @Test
    fun cancellationRejectsNewOperationsUntilBlockedCallReturnsThenRecovers() {
        val operations = Executors.newSingleThreadExecutor()
        val failures = mutableListOf<String>()
        val worker = AndroidTunnelNativeWorker(
            operations,
            reportFailure = { name, _ -> failures += name },
        )
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val recovered = CountDownLatch(1)
        try {
            assertTrue(worker.dispatchOperation("hung-a") {
                entered.countDown()
                assertTrue(release.await(5, TimeUnit.SECONDS))
            })
            assertTrue(entered.await(5, TimeUnit.SECONDS))

            val cancellation = worker.cancelOutstandingOperations("stop a")

            assertFalse(worker.dispatchOperation("unsafe-b") {})
            assertTrue(worker.state().cancelling)
            assertFalse(worker.awaitOperationQuiescence(10))
            release.countDown()
            assertTrue(worker.awaitOperationQuiescence(5_000))
            worker.completeCancellation(cancellation)
            assertFalse(worker.state().cancelling)
            assertTrue(worker.dispatchOperation("safe-c") { recovered.countDown() })
            assertTrue(recovered.await(5, TimeUnit.SECONDS))
            assertEquals(listOf("operation:unsafe-b"), failures)
        } finally {
            release.countDown()
            operations.shutdownNow()
        }
    }

    @Test
    fun restartRequiredPoisonIsPermanentAndVisibleAfterOldCallReturns() {
        val operations = Executors.newSingleThreadExecutor()
        val failures = mutableListOf<String>()
        val worker = AndroidTunnelNativeWorker(
            operations,
            reportFailure = { name, _ -> failures += name },
        )
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        try {
            assertTrue(worker.dispatchOperation("hung") {
                entered.countDown()
                assertTrue(release.await(5, TimeUnit.SECONDS))
            })
            assertTrue(entered.await(5, TimeUnit.SECONDS))
            worker.cancelOutstandingOperations("watchdog")
            worker.markRestartRequired("native cleanup timed out; restart required")
            release.countDown()
            assertTrue(worker.awaitOperationQuiescence(5_000))

            assertFalse(worker.dispatchOperation("later") {})
            val state = worker.state()
            assertTrue(state.restartRequired)
            assertTrue(state.cancelling)
            assertEquals("native cleanup timed out; restart required", state.reason)
            assertEquals(listOf("operation:later"), failures)
        } finally {
            release.countDown()
            operations.shutdownNow()
        }
    }

    @Test
    fun cancellationDropsQueuedOldEpochWithoutRunningIt() {
        val operations = Executors.newSingleThreadExecutor()
        val worker = AndroidTunnelNativeWorker(operations)
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val queuedRan = CountDownLatch(1)
        try {
            worker.dispatchOperation("active") {
                entered.countDown()
                assertTrue(release.await(5, TimeUnit.SECONDS))
            }
            worker.dispatchOperation("queued-old") { queuedRan.countDown() }
            assertTrue(entered.await(5, TimeUnit.SECONDS))

            val cancellation = worker.cancelOutstandingOperations("cancel active and queued")
            release.countDown()
            assertTrue(worker.awaitOperationQuiescence(5_000))
            worker.completeCancellation(cancellation)
            assertFalse(queuedRan.await(100, TimeUnit.MILLISECONDS))
        } finally {
            release.countDown()
            operations.shutdownNow()
        }
    }

    @Test
    fun cancellationCompletesEveryAcceptedQueuedTaskAsDiscardedExactlyOnce() {
        val operations = Executors.newSingleThreadExecutor()
        val worker = AndroidTunnelNativeWorker(operations)
        val releaseExecutorBlocker = CountDownLatch(1)
        val discarded = CountDownLatch(1)
        val discardCalls = AtomicInteger()
        val queuedRan = CountDownLatch(1)
        try {
            operations.execute {
                releaseExecutorBlocker.await()
            }
            assertTrue(
                worker.dispatchOperation(
                    name = "queued",
                    onDiscardedBeforeStart = {
                        discardCalls.incrementAndGet()
                        discarded.countDown()
                    },
                    action = queuedRan::countDown,
                ),
            )
            assertEquals(1, worker.state().acceptedOperationCount)

            worker.cancelOutstandingOperations("permission revoked")

            assertTrue(discarded.await(1, TimeUnit.SECONDS))
            assertEquals(1, discardCalls.get())
            assertEquals(0, worker.state().acceptedOperationCount)
            releaseExecutorBlocker.countDown()
            assertFalse(queuedRan.await(100, TimeUnit.MILLISECONDS))
            assertEquals(1, discardCalls.get())
        } finally {
            releaseExecutorBlocker.countDown()
            worker.shutdownNow()
        }
    }

    @Test
    fun cleanupBarrierRejectsOperationsEvenWhenNoOperationWasActive() {
        val operations = Executors.newSingleThreadExecutor()
        val failures = mutableListOf<String>()
        val worker = AndroidTunnelNativeWorker(
            operations,
            reportFailure = { name, _ -> failures += name },
        )
        val ran = CountDownLatch(1)
        try {
            val generation = worker.cancelOutstandingOperations("bounded cleanup in progress")

            assertTrue(worker.state().cancelling)
            assertFalse(worker.dispatchOperation("overlap") {})
            worker.completeCancellation(generation - 1)
            assertTrue(worker.state().cancelling)
            worker.completeCancellation(generation)
            assertFalse(worker.state().cancelling)
            assertTrue(worker.dispatchOperation("after-cleanup") { ran.countDown() })
            assertTrue(ran.await(5, TimeUnit.SECONDS))
            assertEquals(listOf("operation:overlap"), failures)
        } finally {
            operations.shutdownNow()
        }
    }

    @Test
    fun exactCancellationGenerationOwnerEstablishesOneBarrierAcrossConcurrentCallers() {
        val worker = AndroidTunnelNativeWorker()
        val owner = AndroidVpnServiceExactCancellationGenerationOwner(worker)
        val callers = Executors.newFixedThreadPool(8)
        val ready = CountDownLatch(8)
        val start = CountDownLatch(1)
        val generations = Collections.synchronizedList(mutableListOf<Long>())
        try {
            val results = (0 until 8).map { caller ->
                callers.submit {
                    ready.countDown()
                    assertTrue(start.await(5, TimeUnit.SECONDS))
                    generations += owner.establish("concurrent cleanup $caller")
                }
            }
            assertTrue(ready.await(5, TimeUnit.SECONDS))
            start.countDown()
            results.forEach { result -> result.get(5, TimeUnit.SECONDS) }

            val exactGenerations = generations.toSet()
            assertEquals(setOf(1L), exactGenerations)
            assertTrue(worker.state().cancelling)
            worker.completeCancellation(exactGenerations.single())
            assertFalse(worker.state().cancelling)
        } finally {
            start.countDown()
            callers.shutdownNow()
            worker.shutdownNow()
        }
    }
}

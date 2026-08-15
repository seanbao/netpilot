package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidDurableRecoveryForegroundTakeoverCoordinatorTest {
    @Test
    fun `acknowledgement before await is retained for the exact request`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val request = coordinator.registerRequest()

        assertEquals(1L, request.generation)
        assertEquals(
            AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(1),
            coordinator.acknowledgeRecoveryTakeoverEstablished(request.generation),
        )

        assertEquals(
            AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged(
                requestGeneration = 1,
                acknowledgedThroughGeneration = 1,
            ),
            coordinator.awaitAcknowledgement(request, TimeUnit.SECONDS.toNanos(1)),
        )
        assertEquals(
            AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(1),
            coordinator.acknowledgeRecoveryTakeoverEstablished(request.generation),
        )
    }

    @Test
    fun `exact acknowledgement never releases a later registered request`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val first = coordinator.registerRequest()
        val second = coordinator.registerRequest()

        assertEquals(
            AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(first.generation),
            coordinator.acknowledgeRecoveryTakeoverEstablished(first.generation),
        )

        assertTrue(
            coordinator.awaitAcknowledgement(first, TimeUnit.SECONDS.toNanos(1)) is
                AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged,
        )
        assertEquals(
            AndroidDurableRecoveryForegroundTakeoverOutcome.TimedOut(second.generation),
            coordinator.awaitAcknowledgement(second, TimeUnit.MILLISECONDS.toNanos(5)),
        )

        assertEquals(
            AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(second.generation),
            coordinator.acknowledgeRecoveryTakeoverEstablished(second.generation),
        )
        val secondOutcome = coordinator.awaitAcknowledgement(
            second,
            TimeUnit.SECONDS.toNanos(1),
        )
        assertEquals(
            AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged(2, 2),
            secondOutcome,
        )
    }

    @Test
    fun `completed recovery pass before await is retained for the exact request`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val request = coordinator.registerRequest()
        coordinator.acknowledgeRecoveryTakeoverEstablished(request.generation)

        assertEquals("recovered", coordinator.runRecoveryPass { "recovered" })

        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.Completed(
                requestGeneration = request.generation,
                completedThroughGeneration = request.generation,
            ),
            coordinator.awaitRecoveryPass(request, TimeUnit.SECONDS.toNanos(1)),
        )
    }

    @Test
    fun `ordinary recovery pass still requires an acknowledged requester`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()

        val failure = assertThrows(IllegalStateException::class.java) {
            coordinator.runRecoveryPass { Unit }
        }

        assertEquals(
            "foreground recovery pass requires an established takeover",
            failure.message,
        )
    }

    @Test
    fun `framework recovery pass runs with zero requester coverage`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()

        assertEquals(
            "framework-recovered",
            coordinator.runFrameworkRecoveryPass { "framework-recovered" },
        )

        val later = coordinator.registerRequest()
        coordinator.acknowledgeRecoveryTakeoverEstablished(later.generation)
        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.TimedOut(later.generation),
            coordinator.awaitRecoveryPass(later, TimeUnit.MILLISECONDS.toNanos(5)),
        )
    }

    @Test
    fun `framework recovery pass never covers a requester acknowledged during its operation`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        lateinit var later: AndroidDurableRecoveryForegroundTakeoverRequest

        coordinator.runFrameworkRecoveryPass {
            later = coordinator.registerRequest()
            coordinator.acknowledgeRecoveryTakeoverEstablished(later.generation)
        }

        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.TimedOut(later.generation),
            coordinator.awaitRecoveryPass(later, TimeUnit.MILLISECONDS.toNanos(5)),
        )
        coordinator.runRecoveryPass { Unit }
        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.Completed(
                requestGeneration = later.generation,
                completedThroughGeneration = later.generation,
            ),
            coordinator.awaitRecoveryPass(later, TimeUnit.SECONDS.toNanos(1)),
        )
    }

    @Test
    fun `recovery pass freezes acknowledgement high water before its operation`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val first = coordinator.registerRequest()
        val second = coordinator.registerRequest()
        coordinator.acknowledgeRecoveryTakeoverEstablished(first.generation)

        coordinator.runRecoveryPass {
            coordinator.acknowledgeRecoveryTakeoverEstablished(second.generation)
        }

        assertTrue(
            coordinator.awaitRecoveryPass(first, TimeUnit.SECONDS.toNanos(1)) is
                AndroidDurableRecoveryForegroundPassOutcome.Completed,
        )
        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.TimedOut(second.generation),
            coordinator.awaitRecoveryPass(second, TimeUnit.MILLISECONDS.toNanos(5)),
        )

        coordinator.runRecoveryPass { Unit }
        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.Completed(
                requestGeneration = second.generation,
                completedThroughGeneration = second.generation,
            ),
            coordinator.awaitRecoveryPass(second, TimeUnit.SECONDS.toNanos(1)),
        )
    }

    @Test
    fun `failed recovery pass wakes its covered request without publishing completion`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val request = coordinator.registerRequest()
        coordinator.acknowledgeRecoveryTakeoverEstablished(request.generation)
        val failure = IllegalStateException("injected recovery pass failure")

        assertEquals(
            failure,
            runCatching { coordinator.runRecoveryPass<Unit> { throw failure } }.exceptionOrNull(),
        )
        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.FailedOutcomeUnknown(
                requestGeneration = request.generation,
                failedThroughGeneration = request.generation,
            ),
            coordinator.awaitRecoveryPass(request, TimeUnit.SECONDS.toNanos(1)),
        )

        coordinator.runRecoveryPass { Unit }
        assertTrue(
            coordinator.awaitRecoveryPass(request, TimeUnit.SECONDS.toNanos(1)) is
                AndroidDurableRecoveryForegroundPassOutcome.Completed,
        )
    }

    @Test
    fun `established failure is fenced to the exact acknowledged generation`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val first = coordinator.registerRequest()
        coordinator.acknowledgeRecoveryTakeoverEstablished(first.generation)
        val second = coordinator.registerRequest()
        coordinator.acknowledgeRecoveryTakeoverEstablished(second.generation)
        val third = coordinator.registerRequest()

        assertTrue(
            coordinator.failEstablishedRecoveryOutcomeUnknown(first.generation),
        )
        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.FailedOutcomeUnknown(
                requestGeneration = first.generation,
                failedThroughGeneration = first.generation,
            ),
            coordinator.awaitRecoveryPass(first, TimeUnit.SECONDS.toNanos(1)),
        )
        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.TimedOut(second.generation),
            coordinator.awaitRecoveryPass(second, TimeUnit.MILLISECONDS.toNanos(5)),
        )

        assertTrue(
            coordinator.failEstablishedRecoveryOutcomeUnknown(second.generation),
        )
        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.FailedOutcomeUnknown(
                requestGeneration = second.generation,
                failedThroughGeneration = second.generation,
            ),
            coordinator.awaitRecoveryPass(second, TimeUnit.SECONDS.toNanos(1)),
        )
        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.TimedOut(third.generation),
            coordinator.awaitRecoveryPass(third, TimeUnit.MILLISECONDS.toNanos(5)),
        )
        assertThrows(IllegalArgumentException::class.java) {
            coordinator.failEstablishedRecoveryOutcomeUnknown(third.generation)
        }
    }

    @Test
    fun `established failure never overrides a completed pass`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val request = coordinator.registerRequest()
        coordinator.acknowledgeRecoveryTakeoverEstablished(request.generation)
        coordinator.runRecoveryPass { Unit }

        assertFalse(
            coordinator.failEstablishedRecoveryOutcomeUnknown(request.generation),
        )
        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.Completed(
                requestGeneration = request.generation,
                completedThroughGeneration = request.generation,
            ),
            coordinator.awaitRecoveryPass(request, TimeUnit.SECONDS.toNanos(1)),
        )
    }

    @Test
    fun `foreign and replayed recovery pass tokens cannot advance coverage`() {
        val first = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val second = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val firstRequest = first.registerRequest()
        val secondRequest = second.registerRequest()
        first.acknowledgeRecoveryTakeoverEstablished(firstRequest.generation)
        second.acknowledgeRecoveryTakeoverEstablished(secondRequest.generation)
        val token = first.beginRecoveryPass()

        assertTrue(!second.completeRecoveryPass(token))
        assertTrue(first.completeRecoveryPass(token))
        assertTrue(!first.completeRecoveryPass(token))
    }

    @Test
    fun `one acknowledgement releases every concurrently registered request`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val requestCount = 32
        val registered = CountDownLatch(requestCount)
        val beginAwait = CountDownLatch(1)
        val pool = Executors.newFixedThreadPool(requestCount)
        try {
            val outcomes = (1..requestCount).map {
                pool.submit<Pair<Long, AndroidDurableRecoveryForegroundTakeoverOutcome>> {
                    val request = coordinator.registerRequest()
                    registered.countDown()
                    beginAwait.await(1, TimeUnit.SECONDS)
                    request.generation to coordinator.awaitAcknowledgement(
                        request,
                        TimeUnit.SECONDS.toNanos(1),
                    )
                }
            }
            assertTrue(registered.await(1, TimeUnit.SECONDS))

            beginAwait.countDown()
            assertEquals(
                AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(
                    requestCount.toLong(),
                ),
                coordinator.acknowledgeRecoveryTakeoverEstablished(requestCount.toLong()),
            )

            val completed = outcomes.map { it.get(2, TimeUnit.SECONDS) }
            assertEquals((1L..requestCount.toLong()).toSet(), completed.map { it.first }.toSet())
            completed.forEach { (generation, outcome) ->
                assertEquals(
                    AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged(
                        requestGeneration = generation,
                        acknowledgedThroughGeneration = requestCount.toLong(),
                    ),
                    outcome,
                )
            }
        } finally {
            beginAwait.countDown()
            pool.shutdownNow()
        }
    }

    @Test
    fun `timeout is bounded and the same registered request may observe a later acknowledgement`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val request = coordinator.registerRequest()
        val startedAtNanos = System.nanoTime()

        val outcome = coordinator.awaitAcknowledgement(
            request,
            TimeUnit.MILLISECONDS.toNanos(10),
        )
        val elapsedNanos = System.nanoTime() - startedAtNanos

        assertEquals(
            AndroidDurableRecoveryForegroundTakeoverOutcome.TimedOut(request.generation),
            outcome,
        )
        assertTrue(elapsedNanos < TimeUnit.SECONDS.toNanos(1))
        assertEquals(
            AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(request.generation),
            coordinator.acknowledgeRecoveryTakeoverEstablished(request.generation),
        )
        assertTrue(
            coordinator.awaitAcknowledgement(request, TimeUnit.SECONDS.toNanos(1)) is
                AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged,
        )
    }

    @Test
    fun `interrupt ends the wait and restores the worker thread interrupt flag`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val request = coordinator.registerRequest()
        val waiterThread = AtomicReference<Thread>()
        val entered = CountDownLatch(1)
        val pool = Executors.newSingleThreadExecutor()
        try {
            val waiting = pool.submit<InterruptedResult> {
                waiterThread.set(Thread.currentThread())
                entered.countDown()
                val startedAtNanos = System.nanoTime()
                val outcome = coordinator.awaitAcknowledgement(
                    request,
                    TimeUnit.SECONDS.toNanos(5),
                )
                InterruptedResult(
                    outcome = outcome,
                    interrupted = Thread.currentThread().isInterrupted,
                    elapsedNanos = System.nanoTime() - startedAtNanos,
                )
            }
            assertTrue(entered.await(1, TimeUnit.SECONDS))

            checkNotNull(waiterThread.get()).interrupt()
            val result = waiting.get(1, TimeUnit.SECONDS)

            assertEquals(
                AndroidDurableRecoveryForegroundTakeoverOutcome.Interrupted(request.generation),
                result.outcome,
            )
            assertTrue(result.interrupted)
            assertTrue(result.elapsedNanos < TimeUnit.SECONDS.toNanos(1))
        } finally {
            pool.shutdownNow()
        }
    }

    @Test
    fun `interrupt ends recovery pass wait and restores the worker thread interrupt flag`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val request = coordinator.registerRequest()
        coordinator.acknowledgeRecoveryTakeoverEstablished(request.generation)
        val waiterThread = AtomicReference<Thread>()
        val entered = CountDownLatch(1)
        val pool = Executors.newSingleThreadExecutor()
        try {
            val waiting = pool.submit<PassInterruptedResult> {
                waiterThread.set(Thread.currentThread())
                entered.countDown()
                val startedAtNanos = System.nanoTime()
                val outcome = coordinator.awaitRecoveryPass(
                    request,
                    TimeUnit.SECONDS.toNanos(5),
                )
                PassInterruptedResult(
                    outcome = outcome,
                    interrupted = Thread.currentThread().isInterrupted,
                    elapsedNanos = System.nanoTime() - startedAtNanos,
                )
            }
            assertTrue(entered.await(1, TimeUnit.SECONDS))

            checkNotNull(waiterThread.get()).interrupt()
            val result = waiting.get(1, TimeUnit.SECONDS)

            assertEquals(
                AndroidDurableRecoveryForegroundPassOutcome.Interrupted(request.generation),
                result.outcome,
            )
            assertTrue(result.interrupted)
            assertTrue(result.elapsedNanos < TimeUnit.SECONDS.toNanos(1))
        } finally {
            pool.shutdownNow()
        }
    }

    @Test
    fun `acknowledgement without a request does not satisfy the next generation`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()

        assertEquals(
            AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Unknown(1),
            coordinator.acknowledgeRecoveryTakeoverEstablished(1),
        )
        val request = coordinator.registerRequest()

        assertEquals(
            AndroidDurableRecoveryForegroundTakeoverOutcome.TimedOut(request.generation),
            coordinator.awaitAcknowledgement(request, TimeUnit.MILLISECONDS.toNanos(5)),
        )
        assertThrows(IllegalArgumentException::class.java) {
            coordinator.acknowledgeRecoveryTakeoverEstablished(0)
        }
    }

    @Test
    fun `foreign request and nonpositive timeout fail before waiting`() {
        val first = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val second = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val request = first.registerRequest()

        assertThrows(IllegalArgumentException::class.java) {
            second.awaitAcknowledgement(request, TimeUnit.SECONDS.toNanos(1))
        }
        assertThrows(IllegalArgumentException::class.java) {
            first.awaitAcknowledgement(request, 0)
        }
    }

    @Test
    fun `client enforces register launch await order and preserves ack before await`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val events = mutableListOf<String>()
        val client = AndroidDurableRecoveryForegroundTakeoverClient(
            launcher = AndroidDurableRecoveryForegroundTakeoverLauncher { request ->
                events += "launch:${request.generation}"
                assertEquals(
                    AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(
                        request.generation,
                    ),
                    AndroidPlatformNativeServiceIntentContract.decodeStart(
                        AndroidPlatformNativeServiceIntentContract.encodeRecovery(
                            request.generation,
                        ),
                    ),
                )
                assertEquals(
                    AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(
                        request.generation,
                    ),
                    coordinator.acknowledgeRecoveryTakeoverEstablished(request.generation),
                )
            },
            timeoutNanos = TimeUnit.SECONDS.toNanos(1),
            requester = RecordingRequester(coordinator, events),
        )

        val outcome = client.launchAndAwaitAcknowledgement()

        assertEquals(listOf("register:1", "launch:1", "await:1"), events)
        assertEquals(
            AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged(1, 1),
            outcome,
        )
    }

    @Test
    fun `client retains its unforgeable request through recovery pass wait`() {
        val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val client = AndroidDurableRecoveryForegroundTakeoverClient(
            launcher = AndroidDurableRecoveryForegroundTakeoverLauncher { request ->
                coordinator.acknowledgeRecoveryTakeoverEstablished(request.generation)
            },
            timeoutNanos = TimeUnit.SECONDS.toNanos(1),
            requester = coordinator,
        )
        val session = client.launchAndAwaitAcknowledgementSession()
        coordinator.runRecoveryPass { Unit }

        assertTrue(
            session.outcome is AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged,
        )
        assertEquals(
            AndroidDurableRecoveryForegroundPassOutcome.Completed(
                requestGeneration = session.request.generation,
                completedThroughGeneration = session.request.generation,
            ),
            client.awaitRecoveryPass(session, TimeUnit.SECONDS.toNanos(1)),
        )
    }

    @Test
    fun `client propagates launcher failure without entering acknowledgement wait`() {
        val requester = FakeRequester()
        val client = AndroidDurableRecoveryForegroundTakeoverClient(
            launcher = AndroidDurableRecoveryForegroundTakeoverLauncher {
                error("launch failed")
            },
            timeoutNanos = TimeUnit.SECONDS.toNanos(1),
            requester = requester,
        )

        val failure = assertThrows(IllegalStateException::class.java) {
            client.launchAndAwaitAcknowledgement()
        }

        assertEquals("launch failed", failure.message)
        assertEquals(1, requester.registrations)
        assertEquals(0, requester.awaits)
    }

    private data class InterruptedResult(
        val outcome: AndroidDurableRecoveryForegroundTakeoverOutcome,
        val interrupted: Boolean,
        val elapsedNanos: Long,
    )

    private data class PassInterruptedResult(
        val outcome: AndroidDurableRecoveryForegroundPassOutcome,
        val interrupted: Boolean,
        val elapsedNanos: Long,
    )

    private class RecordingRequester(
        private val delegate: AndroidDurableRecoveryForegroundTakeoverCoordinator,
        private val events: MutableList<String>,
    ) : AndroidDurableRecoveryForegroundTakeoverRequester {
        override fun registerRequest(): AndroidDurableRecoveryForegroundTakeoverRequest =
            delegate.registerRequest().also { request ->
                events += "register:${request.generation}"
            }

        override fun awaitAcknowledgement(
            request: AndroidDurableRecoveryForegroundTakeoverRequest,
            timeoutNanos: Long,
        ): AndroidDurableRecoveryForegroundTakeoverOutcome {
            events += "await:${request.generation}"
            return delegate.awaitAcknowledgement(request, timeoutNanos)
        }

        override fun awaitRecoveryPass(
            request: AndroidDurableRecoveryForegroundTakeoverRequest,
            timeoutNanos: Long,
        ): AndroidDurableRecoveryForegroundPassOutcome {
            events += "pass:${request.generation}"
            return delegate.awaitRecoveryPass(request, timeoutNanos)
        }
    }

    private class FakeRequester : AndroidDurableRecoveryForegroundTakeoverRequester {
        private val identity = Any()
        var registrations = 0
        var awaits = 0

        override fun registerRequest(): AndroidDurableRecoveryForegroundTakeoverRequest {
            registrations += 1
            return AndroidDurableRecoveryForegroundTakeoverRequest(
                generation = registrations.toLong(),
                coordinatorIdentity = identity,
            )
        }

        override fun awaitAcknowledgement(
            request: AndroidDurableRecoveryForegroundTakeoverRequest,
            timeoutNanos: Long,
        ): AndroidDurableRecoveryForegroundTakeoverOutcome {
            awaits += 1
            return AndroidDurableRecoveryForegroundTakeoverOutcome.TimedOut(request.generation)
        }

        override fun awaitRecoveryPass(
            request: AndroidDurableRecoveryForegroundTakeoverRequest,
            timeoutNanos: Long,
        ): AndroidDurableRecoveryForegroundPassOutcome =
            AndroidDurableRecoveryForegroundPassOutcome.TimedOut(request.generation)
    }
}

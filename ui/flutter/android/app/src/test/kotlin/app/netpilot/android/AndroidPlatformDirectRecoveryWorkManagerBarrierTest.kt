package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.ExecutionException
import java.util.concurrent.Executors
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDirectRecoveryWorkManagerBarrierTest {
    @Test
    fun `inactive callers can choose immediate or caller-owned execution`() {
        val barrier = barrier()
        val releases = mutableListOf<AndroidPlatformDirectRecoveryWorkManagerBarrierRelease>()
        var callerOwnedRuns = 0

        assertFalse(barrier.deferIfActive { callerOwnedRuns += 1 })
        assertEquals(0, callerOwnedRuns)
        assertFalse(barrier.runOrDeferWithRelease(releases::add))

        assertEquals(
            listOf(AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Inactive),
            releases,
        )
    }

    @Test
    fun `same session keeps its first deadline and another session is rejected`() {
        val barrier = barrier(timeoutMs = 50)

        assertFalse(barrier.isActive())
        assertEquals(150L, barrier.activate(SESSION_ONE, nowMonotonicMs = 100))
        assertTrue(barrier.isActive())
        assertEquals(150L, barrier.activate(SESSION_ONE, nowMonotonicMs = 149))
        assertNull(barrier.activate(SESSION_TWO, nowMonotonicMs = 149))
        assertFalse(barrier.expire(nowMonotonicMs = 149))
        assertTrue(barrier.expire(nowMonotonicMs = 150))
        assertFalse(barrier.isActive())

        assertEquals(250L, barrier.activate(SESSION_TWO, nowMonotonicMs = 200))
        assertTrue(barrier.resolveTerminal(SESSION_TWO))
    }

    @Test
    fun `near-simultaneous direct callbacks elect one cold Service launcher per session`() {
        val barrier = barrier(timeoutMs = 50)
        val leaderReleases = mutableListOf<AndroidPlatformDirectRecoveryWorkManagerBarrierRelease>()
        var peerReleases = 0

        assertEquals(
            AndroidPlatformDirectRecoveryColdLaunchAdmission(150L, ownsServiceLaunch = true),
            barrier.activateForColdLaunch(SESSION_ONE, nowMonotonicMs = 100) { release ->
                leaderReleases += release
            },
        )
        assertEquals(
            AndroidPlatformDirectRecoveryColdLaunchAdmission(150L, ownsServiceLaunch = false),
            barrier.activateForColdLaunch(SESSION_ONE, nowMonotonicMs = 149) {
                peerReleases += 1
            },
        )
        assertNull(barrier.activateForColdLaunch(SESSION_TWO, nowMonotonicMs = 149))
        assertTrue(barrier.resolveFallback(SESSION_ONE))
        assertEquals(
            listOf(AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Fallback),
            leaderReleases,
        )
        assertEquals(0, peerReleases)
        assertEquals(
            AndroidPlatformDirectRecoveryColdLaunchAdmission(250L, ownsServiceLaunch = true),
            barrier.activateForColdLaunch(SESSION_TWO, nowMonotonicMs = 200),
        )
    }

    @Test
    fun `terminal resolution flushes callbacks in registration order exactly once`() {
        val barrier = barrier()
        val events = mutableListOf<String>()
        barrier.activate(SESSION_ONE, nowMonotonicMs = 10)

        assertTrue(barrier.deferWithReleaseIfActive { release -> events += "first:$release" })
        assertTrue(barrier.deferWithReleaseIfActive { release -> events += "second:$release" })
        assertTrue(barrier.resolveTerminal(SESSION_ONE))
        assertFalse(barrier.resolveTerminal(SESSION_ONE))
        assertFalse(barrier.resolveFallback(SESSION_ONE))
        assertFalse(barrier.expire(nowMonotonicMs = Long.MAX_VALUE))

        assertEquals(
            listOf(
                "first:${AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Terminal}",
                "second:${AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Terminal}",
            ),
            events,
        )
    }

    @Test
    fun `deadline expiry flushes fallback once`() {
        val barrier = barrier(timeoutMs = 100)
        val releases = mutableListOf<AndroidPlatformDirectRecoveryWorkManagerBarrierRelease>()
        barrier.activate(SESSION_ONE, nowMonotonicMs = 1_000)
        barrier.deferWithReleaseIfActive(releases::add)

        assertFalse(barrier.expire(nowMonotonicMs = 1_099))
        assertTrue(barrier.expire(nowMonotonicMs = 1_100))
        assertFalse(barrier.expire(nowMonotonicMs = 1_101))
        assertFalse(barrier.resolveFallback(SESSION_ONE))
        assertEquals(
            listOf(AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Fallback),
            releases,
        )
    }

    @Test
    fun `pre-deadline inspection is read-only and cannot fence terminal release`() {
        val barrier = barrier(timeoutMs = 100)
        val releases = mutableListOf<AndroidPlatformDirectRecoveryWorkManagerBarrierRelease>()
        barrier.activate(SESSION_ONE, nowMonotonicMs = 1_000)
        barrier.deferWithReleaseIfActive(releases::add)

        assertFalse(barrier.isExpiredAt(nowMonotonicMs = 1_099))
        assertTrue(barrier.isActive())
        assertTrue(barrier.isExpiredAt(nowMonotonicMs = 1_100))
        assertTrue(barrier.isActive())
        assertTrue(barrier.resolveTerminal(SESSION_ONE))

        assertEquals(
            listOf(AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Terminal),
            releases,
        )
    }

    @Test
    fun `callback failure cannot strand later callbacks`() {
        val barrier = barrier()
        val events = mutableListOf<String>()
        val firstFailure = IllegalStateException("first failed")
        val secondFailure = IllegalArgumentException("second failed")
        barrier.activate(SESSION_ONE, nowMonotonicMs = 0)
        barrier.deferIfActive {
            events += "first"
            throw firstFailure
        }
        barrier.deferIfActive { events += "second" }
        barrier.deferIfActive {
            events += "third"
            throw secondFailure
        }

        val thrown = assertThrows(IllegalStateException::class.java) {
            barrier.resolveFallback(SESSION_ONE)
        }

        assertSame(firstFailure, thrown)
        assertEquals(listOf(secondFailure), thrown.suppressed.toList())
        assertEquals(listOf("first", "second", "third"), events)
        assertFalse(barrier.resolveFallback(SESSION_ONE))
        assertFalse(barrier.deferIfActive { events += "unexpected" })
    }

    @Test
    fun `terminal callback failure explicitly rearms WorkManager after the full drain`() {
        val barrier = barrier()
        val events = mutableListOf<String>()
        val failures = mutableListOf<Pair<String, Throwable>>()
        val rearms = mutableListOf<Triple<Long, String, String>>()
        val expected = IllegalStateException("terminal callback failed")
        val coordinator = AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(
            barrier = barrier,
            sessionPrefix = "test-direct",
            initializeWorkManager = { context: String -> events += "initialized:$context" },
            requestWorkManagerRearm = { generation, context, reason ->
                events += "rearm"
                rearms += Triple(generation, context, reason)
                true
            },
            reportFailure = { reason, failure -> failures += reason to failure },
        )
        coordinator.activateForColdLaunch("context-one", nowMonotonicMs = 0)
        coordinator.deferIfActive {
            events += "failed"
            throw expected
        }
        coordinator.deferIfActive { events += "later" }

        assertFalse(coordinator.resolveTerminalSafely())

        assertEquals(listOf("failed", "later", "initialized:context-one", "rearm"), events)
        assertEquals(listOf(Triple(1L, "context-one", "terminal release")), rearms)
        assertEquals(listOf("terminal" to expected), failures)
        assertFalse(coordinator.isActive())
    }

    @Test
    fun `fallback callback failure still requests one generation keyed broad rearm`() {
        val barrier = barrier()
        val failures = mutableListOf<Pair<String, Throwable>>()
        var rearms = 0
        val expected = IllegalStateException("fallback callback failed")
        val coordinator = AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(
            barrier = barrier,
            sessionPrefix = "test-direct",
            initializeWorkManager = { _: String -> Unit },
            requestWorkManagerRearm = { generation, context, reason ->
                assertEquals(1L, generation)
                assertEquals("context-one", context)
                assertEquals("fallback release", reason)
                rearms += 1
                true
            },
            reportFailure = { reason, failure -> failures += reason to failure },
        )
        coordinator.activateForColdLaunch("context-one", nowMonotonicMs = 0)
        coordinator.deferIfActive { throw expected }

        assertFalse(coordinator.resolveFallbackSafely())

        assertEquals(1, rearms)
        assertEquals(listOf("fallback" to expected), failures)
        assertFalse(coordinator.isActive())
    }

    @Test
    fun `release generation rejects a new cold activation through drain and initialization`() {
        val barrier = barrier()
        val executor = Executors.newSingleThreadExecutor()
        val callbackEntered = CountDownLatch(1)
        val releaseCallback = CountDownLatch(1)
        val initializationEntered = CountDownLatch(1)
        val releaseInitialization = CountDownLatch(1)
        val rearmRequestEntered = CountDownLatch(1)
        val releaseRearmRequest = CountDownLatch(1)
        val events = mutableListOf<String>()
        val expected = IllegalStateException("terminal callback failed")
        var rearms = 0
        val coordinator = AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(
            barrier = barrier,
            sessionPrefix = "test-direct",
            initializeWorkManager = { _: String ->
                events += "initializing"
                initializationEntered.countDown()
                assertTrue(releaseInitialization.await(5, TimeUnit.SECONDS))
                events += "initialized"
            },
            requestWorkManagerRearm = { generation, _, _ ->
                assertEquals(1L, generation)
                events += "rearm"
                rearmRequestEntered.countDown()
                assertTrue(releaseRearmRequest.await(5, TimeUnit.SECONDS))
                rearms += 1
                true
            },
            reportFailure = { _, _ -> Unit },
        )
        coordinator.activateForColdLaunch("context-one", nowMonotonicMs = 0)
        coordinator.deferIfActive {
            events += "first"
            callbackEntered.countDown()
            assertTrue(releaseCallback.await(5, TimeUnit.SECONDS))
            throw expected
        }
        coordinator.deferIfActive { events += "later" }

        try {
            val resolution = executor.submit<Boolean> { coordinator.resolveTerminalSafely() }
            assertTrue(callbackEntered.await(5, TimeUnit.SECONDS))
            assertNull(coordinator.activateForColdLaunch("context-two", nowMonotonicMs = 1))
            releaseCallback.countDown()
            assertTrue(initializationEntered.await(5, TimeUnit.SECONDS))
            assertEquals(listOf("first", "later", "initializing"), events)
            assertNull(coordinator.activateForColdLaunch("context-two", nowMonotonicMs = 2))
            releaseInitialization.countDown()
            assertTrue(rearmRequestEntered.await(5, TimeUnit.SECONDS))
            assertNull(coordinator.activateForColdLaunch("context-two", nowMonotonicMs = 3))
            releaseRearmRequest.countDown()

            assertFalse(resolution.get(5, TimeUnit.SECONDS))
            assertEquals(listOf("first", "later", "initializing", "initialized", "rearm"), events)
            assertEquals(1, rearms)
            assertFalse(coordinator.isActive())
            assertTrue(
                requireNotNull(
                    coordinator.activateForColdLaunch("context-two", nowMonotonicMs = 4),
                ).ownsServiceLaunch,
            )
        } finally {
            releaseCallback.countDown()
            releaseInitialization.countDown()
            releaseRearmRequest.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `initialization failure leaves no delayed old generation rearm`() {
        val barrier = barrier()
        val expected = IllegalStateException("WorkManager init failed")
        val failures = mutableListOf<Pair<String, Throwable>>()
        var rearms = 0
        val coordinator = AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(
            barrier = barrier,
            sessionPrefix = "test-direct",
            initializeWorkManager = { _: String -> throw expected },
            requestWorkManagerRearm = { _, _, _ ->
                rearms += 1
                true
            },
            reportFailure = { reason, failure -> failures += reason to failure },
        )
        coordinator.activateForColdLaunch("context-one", nowMonotonicMs = 0)

        assertTrue(coordinator.resolveFallbackSafely())

        assertEquals(0, rearms)
        assertEquals(
            listOf("fallback release WorkManager initialization" to expected),
            failures,
        )
        assertFalse(coordinator.isActive())
        assertTrue(
            requireNotNull(
                coordinator.activateForColdLaunch("context-two", nowMonotonicMs = 1),
            ).ownsServiceLaunch,
        )
    }

    @Test
    fun `activation rechecks current cold eligibility inside the owner fence`() {
        val barrier = barrier()
        var coldEligible = false
        val coordinator = AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(
            barrier = barrier,
            sessionPrefix = "test-direct",
            canActivate = { _: String -> coldEligible },
            initializeWorkManager = { _: String -> Unit },
            requestWorkManagerRearm = { _, _, _ -> true },
            reportFailure = { _, failure -> throw failure },
        )

        assertNull(coordinator.activateForColdLaunch("stale-context", nowMonotonicMs = 0))
        assertFalse(coordinator.isActive())
        assertFalse(barrier.isActive())

        coldEligible = true
        assertTrue(
            requireNotNull(
                coordinator.activateForColdLaunch("current-context", nowMonotonicMs = 1),
            ).ownsServiceLaunch,
        )
        assertTrue(coordinator.isActive())
    }

    @Test
    fun `overlapping WorkManager openings reject activation until the last lease closes`() {
        val barrier = barrier()
        val executor = Executors.newFixedThreadPool(2)
        val openingsEntered = CountDownLatch(2)
        val releaseFirstOpening = CountDownLatch(1)
        val releaseSecondOpening = CountDownLatch(1)
        val firstFailure = IllegalStateException("first WorkManager opening failed")
        val coordinator = AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(
            barrier = barrier,
            sessionPrefix = "test-direct",
            initializeWorkManager = { _: String -> Unit },
            requestWorkManagerRearm = { _, _, _ -> true },
            reportFailure = { _, failure -> throw failure },
        )

        fun openWorkManager(
            release: CountDownLatch,
            failure: Throwable? = null,
        ) = executor.submit<Boolean> {
            coordinator.runOrDefer(
                immediate = {
                    openingsEntered.countDown()
                    assertTrue(release.await(5, TimeUnit.SECONDS))
                    failure?.let { throw it }
                },
                deferred = { error("inactive coordinator unexpectedly deferred WorkManager") },
            )
        }

        try {
            val first = openWorkManager(releaseFirstOpening, firstFailure)
            val second = openWorkManager(releaseSecondOpening)
            assertTrue(openingsEntered.await(5, TimeUnit.SECONDS))
            assertNull(coordinator.activateForColdLaunch("blocked", nowMonotonicMs = 0))

            releaseFirstOpening.countDown()
            val thrown = assertThrows(ExecutionException::class.java) {
                first.get(5, TimeUnit.SECONDS)
            }
            assertSame(firstFailure, thrown.cause)
            assertNull(coordinator.activateForColdLaunch("still-blocked", nowMonotonicMs = 1))

            releaseSecondOpening.countDown()
            assertFalse(second.get(5, TimeUnit.SECONDS))
            assertTrue(
                requireNotNull(
                    coordinator.activateForColdLaunch("allowed", nowMonotonicMs = 2),
                ).ownsServiceLaunch,
            )
        } finally {
            releaseFirstOpening.countDown()
            releaseSecondOpening.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `opening that finishes before release cannot expose Idle while release is fenced`() {
        val barrier = barrier()
        val executor = Executors.newSingleThreadExecutor()
        val initializationEntered = CountDownLatch(1)
        val releaseInitialization = CountDownLatch(1)
        val coordinator = AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(
            barrier = barrier,
            sessionPrefix = "test-direct",
            initializeWorkManager = { _: String ->
                initializationEntered.countDown()
                assertTrue(releaseInitialization.await(5, TimeUnit.SECONDS))
            },
            requestWorkManagerRearm = { _, _, _ -> true },
            reportFailure = { _, failure -> throw failure },
        )
        coordinator.activateForColdLaunch("context-one", nowMonotonicMs = 0)

        try {
            val resolution = executor.submit<Boolean> { coordinator.resolveFallbackSafely() }
            assertTrue(initializationEntered.await(5, TimeUnit.SECONDS))
            assertFalse(
                coordinator.runOrDefer(
                    immediate = { preparedForDeferral -> assertTrue(preparedForDeferral) },
                    deferred = { error("drained barrier unexpectedly retained WorkManager") },
                ),
            )

            assertNull(coordinator.activateForColdLaunch("blocked", nowMonotonicMs = 1))
            releaseInitialization.countDown()
            assertTrue(resolution.get(5, TimeUnit.SECONDS))
            assertTrue(
                requireNotNull(
                    coordinator.activateForColdLaunch("allowed", nowMonotonicMs = 2),
                ).ownsServiceLaunch,
            )
        } finally {
            releaseInitialization.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `caller that loses its generation during preparation defers once behind the successor`() {
        val barrier = barrier()
        val events = mutableListOf<String>()
        var preparations = 0
        val coordinator = AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(
            barrier = barrier,
            sessionPrefix = "test-direct",
            initializeWorkManager = { _: String -> Unit },
            requestWorkManagerRearm = { _, _, _ -> true },
            reportFailure = { _, failure -> throw failure },
        )
        coordinator.activateForColdLaunch("context-one", nowMonotonicMs = 0)

        assertTrue(
            coordinator.runOrDefer(
                prepareForDeferral = {
                    preparations += 1
                    assertTrue(coordinator.resolveTerminalSafely())
                    assertTrue(
                        requireNotNull(
                            coordinator.activateForColdLaunch(
                                "context-two",
                                nowMonotonicMs = 1,
                            ),
                        ).ownsServiceLaunch,
                    )
                },
                immediate = { events += "unexpected-immediate" },
                deferred = { events += "successor-deferred" },
            ),
        )

        assertEquals(1, preparations)
        assertTrue(events.isEmpty())
        assertTrue(coordinator.resolveTerminalSafely())
        assertEquals(listOf("successor-deferred"), events)
    }

    @Test
    fun `preparation failure preserves the active generation without an opening leak`() {
        val barrier = barrier()
        val expected = IllegalStateException("direct deadline arm failed")
        val coordinator = AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(
            barrier = barrier,
            sessionPrefix = "test-direct",
            initializeWorkManager = { _: String -> Unit },
            requestWorkManagerRearm = { _, _, _ -> true },
            reportFailure = { _, failure -> throw failure },
        )
        coordinator.activateForColdLaunch("context-one", nowMonotonicMs = 0)

        val thrown = assertThrows(IllegalStateException::class.java) {
            coordinator.runOrDefer(
                prepareForDeferral = { throw expected },
                immediate = { error("failed preparation unexpectedly opened WorkManager") },
                deferred = { error("failed preparation unexpectedly registered a callback") },
            )
        }

        assertSame(expected, thrown)
        assertTrue(coordinator.isActive())
        assertFalse(
            requireNotNull(
                coordinator.activateForColdLaunch("context-two", nowMonotonicMs = 1),
            ).ownsServiceLaunch,
        )
        assertTrue(coordinator.resolveTerminalSafely())
        assertFalse(coordinator.isActive())
    }

    @Test
    fun `release completion stays Opening while a raced WorkManager opener still owns its lease`() {
        val barrier = barrier()
        val executor = Executors.newFixedThreadPool(2)
        val initializationEntered = CountDownLatch(1)
        val releaseInitialization = CountDownLatch(1)
        val openingEntered = CountDownLatch(1)
        val releaseOpening = CountDownLatch(1)
        val coordinator = AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(
            barrier = barrier,
            sessionPrefix = "test-direct",
            initializeWorkManager = { _: String ->
                initializationEntered.countDown()
                assertTrue(releaseInitialization.await(5, TimeUnit.SECONDS))
            },
            requestWorkManagerRearm = { _, _, _ -> true },
            reportFailure = { _, failure -> throw failure },
        )
        coordinator.activateForColdLaunch("context-one", nowMonotonicMs = 0)

        try {
            val resolution = executor.submit<Boolean> { coordinator.resolveFallbackSafely() }
            assertTrue(initializationEntered.await(5, TimeUnit.SECONDS))
            val opening = executor.submit<Boolean> {
                coordinator.runOrDefer(
                    immediate = { preparedForDeferral ->
                        assertTrue(preparedForDeferral)
                        openingEntered.countDown()
                        assertTrue(releaseOpening.await(5, TimeUnit.SECONDS))
                    },
                    deferred = { error("drained barrier unexpectedly retained WorkManager") },
                )
            }
            assertTrue(openingEntered.await(5, TimeUnit.SECONDS))

            releaseInitialization.countDown()
            assertTrue(resolution.get(5, TimeUnit.SECONDS))
            assertFalse(coordinator.isActive())
            assertNull(coordinator.activateForColdLaunch("blocked", nowMonotonicMs = 1))

            releaseOpening.countDown()
            assertFalse(opening.get(5, TimeUnit.SECONDS))
            assertTrue(
                requireNotNull(
                    coordinator.activateForColdLaunch("allowed", nowMonotonicMs = 2),
                ).ownsServiceLaunch,
            )
        } finally {
            releaseInitialization.countDown()
            releaseOpening.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `callbacks registered during resolution join the same ordered drain`() {
        val barrier = barrier()
        val executor = Executors.newSingleThreadExecutor()
        val firstEntered = CountDownLatch(1)
        val releaseFirst = CountDownLatch(1)
        val events = mutableListOf<String>()
        barrier.activate(SESSION_ONE, nowMonotonicMs = 0)
        barrier.deferIfActive {
            events += "first"
            firstEntered.countDown()
            assertTrue(releaseFirst.await(5, TimeUnit.SECONDS))
        }

        try {
            val resolution = executor.submit<Boolean> {
                barrier.resolveTerminal(SESSION_ONE)
            }
            assertTrue(firstEntered.await(5, TimeUnit.SECONDS))
            assertTrue(barrier.isActive())
            assertTrue(barrier.deferIfActive { events += "late-one" })
            assertTrue(barrier.deferIfActive { events += "late-two" })
            assertNull(barrier.activate(SESSION_TWO, nowMonotonicMs = 1))
            releaseFirst.countDown()

            assertTrue(resolution.get(5, TimeUnit.SECONDS))
            assertFalse(barrier.isActive())
            assertEquals(listOf("first", "late-one", "late-two"), events)
            assertEquals(101L, barrier.activate(SESSION_TWO, nowMonotonicMs = 1))
        } finally {
            releaseFirst.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `concurrent registrations are invoked once without loss`() {
        val barrier = barrier()
        val workers = 8
        val registrationsPerWorker = 100
        val executor = Executors.newFixedThreadPool(workers)
        val start = CountDownLatch(1)
        val registered = CountDownLatch(workers)
        val invocationCounts = Array(workers * registrationsPerWorker) { AtomicInteger() }
        barrier.activate(SESSION_ONE, nowMonotonicMs = 0)

        try {
            repeat(workers) { worker ->
                executor.execute {
                    assertTrue(start.await(5, TimeUnit.SECONDS))
                    repeat(registrationsPerWorker) { offset ->
                        val index = worker * registrationsPerWorker + offset
                        assertTrue(
                            barrier.deferIfActive {
                                invocationCounts[index].incrementAndGet()
                            },
                        )
                    }
                    registered.countDown()
                }
            }
            start.countDown()
            assertTrue(registered.await(5, TimeUnit.SECONDS))
            assertTrue(barrier.resolveTerminal(SESSION_ONE))

            assertTrue(invocationCounts.all { count -> count.get() == 1 })
        } finally {
            executor.shutdownNow()
        }
    }

    @Test
    fun `fallback arm is asynchronous and successful requests coalesce`() {
        val tasks = ArrayDeque<Runnable>()
        var arms = 0
        val owner = AndroidPlatformDirectRecoveryWorkManagerFallbackSingleFlight(
            dispatcher = queuedDispatcher(tasks),
            arm = { arms += 1 },
            reportFailure = { _, failure -> throw failure },
        )

        assertTrue(owner.request(1, "expiry"))
        assertTrue(owner.request(1, "launch failure"))
        assertEquals(0, arms)
        assertEquals(1, tasks.size)

        tasks.removeFirst().run()

        assertEquals(1, arms)
        assertTrue(tasks.isEmpty())
        assertTrue(owner.request(1, "duplicate after success"))
        assertTrue(tasks.isEmpty())
    }

    @Test
    fun `failed fallback arm autonomously retries once without another request`() {
        val tasks = ArrayDeque<Runnable>()
        val failures = mutableListOf<Pair<String, Throwable>>()
        var arms = 0
        val expectedFailure = IllegalStateException("first arm failed")
        val owner = AndroidPlatformDirectRecoveryWorkManagerFallbackSingleFlight(
            dispatcher = queuedDispatcher(tasks),
            arm = {
                arms += 1
                if (arms == 1) throw expectedFailure
            },
            reportFailure = { reason, failure -> failures += reason to failure },
        )

        assertTrue(owner.request(7, "expiry"))
        tasks.removeFirst().run()

        assertEquals(2, arms)
        assertEquals(listOf("expiry" to expectedFailure), failures)
        assertTrue(tasks.isEmpty())
    }

    @Test
    fun `fallback arm stops after one bounded retry`() {
        val tasks = ArrayDeque<Runnable>()
        val failures = mutableListOf<Pair<String, Throwable>>()
        val first = IllegalStateException("first arm failed")
        val second = IllegalArgumentException("retry arm failed")
        var arms = 0
        val owner = AndroidPlatformDirectRecoveryWorkManagerFallbackSingleFlight(
            dispatcher = queuedDispatcher(tasks),
            arm = {
                arms += 1
                throw if (arms == 1) first else second
            },
            reportFailure = { reason, failure -> failures += reason to failure },
        )

        assertTrue(owner.request(9, "terminal release"))
        tasks.removeFirst().run()

        assertEquals(2, arms)
        assertEquals(
            listOf(
                "terminal release" to first,
                "terminal release (bounded retry)" to second,
            ),
            failures,
        )
        assertTrue(tasks.isEmpty())
    }

    @Test
    fun `newer fallback generation queued behind a confirmed flight is not lost`() {
        val tasks = ArrayDeque<Runnable>()
        var arms = 0
        val owner = AndroidPlatformDirectRecoveryWorkManagerFallbackSingleFlight(
            dispatcher = queuedDispatcher(tasks),
            arm = { arms += 1 },
            reportFailure = { _, failure -> throw failure },
        )

        assertTrue(owner.request(1, "generation one"))
        assertTrue(owner.request(2, "generation two"))
        assertEquals(1, tasks.size)

        tasks.removeFirst().run()

        assertEquals(1, arms)
        assertEquals(1, tasks.size)
        tasks.removeFirst().run()
        assertEquals(2, arms)
        assertTrue(tasks.isEmpty())
        assertTrue(owner.request(1, "old completed generation"))
        assertTrue(owner.request(2, "new completed generation"))
        assertTrue(tasks.isEmpty())
    }

    @Test
    fun `executor rejection cannot claim a concurrently submitting generation`() {
        val tasks = ArrayDeque<Runnable>()
        val failures = mutableListOf<Pair<String, Throwable>>()
        val rejected = RejectedExecutionException("injected submission rejection")
        var submissions = 0
        var arms = 0
        lateinit var owner: AndroidPlatformDirectRecoveryWorkManagerFallbackSingleFlight
        owner = AndroidPlatformDirectRecoveryWorkManagerFallbackSingleFlight(
            dispatcher = AndroidPlatformDirectRecoveryReleaseDispatcher { _, _, action ->
                submissions += 1
                if (submissions == 1) {
                    assertFalse(owner.request(2, "generation two during submission"))
                    throw rejected
                }
                tasks.addLast(Runnable(action))
                true
            },
            arm = { arms += 1 },
            reportFailure = { reason, failure -> failures += reason to failure },
        )

        assertFalse(owner.request(1, "generation one"))
        assertEquals(listOf("generation one" to rejected), failures)
        assertTrue(tasks.isEmpty())

        assertTrue(owner.request(2, "generation two retry"))
        assertEquals(1, tasks.size)
        tasks.removeFirst().run()

        assertEquals(1, arms)
        assertTrue(tasks.isEmpty())
    }

    @Test
    fun `accepted fallback which never starts releases flight and advances queued generation`() {
        val tasks = ArrayDeque<Runnable>()
        var acceptedFailure:
            ((AndroidPlatformDirectRecoveryReleaseTerminal) -> Unit)? = null
        var submissions = 0
        var arms = 0
        val owner = AndroidPlatformDirectRecoveryWorkManagerFallbackSingleFlight(
            dispatcher = AndroidPlatformDirectRecoveryReleaseDispatcher {
                    _, onFailure, action ->
                submissions += 1
                if (submissions == 1) {
                    acceptedFailure = onFailure
                } else {
                    tasks.addLast(Runnable(action))
                }
                true
            },
            arm = { arms += 1 },
            reportFailure = { _, _ -> Unit },
        )

        assertTrue(owner.request(1, "generation one"))
        assertTrue(owner.request(2, "generation two"))
        assertTrue(tasks.isEmpty())

        requireNotNull(acceptedFailure).invoke(
            AndroidPlatformDirectRecoveryReleaseTerminal(
                ticket = AndroidPlatformDirectRecoveryReleaseTicket(1, 1),
                name = "workmanager-fallback-1",
                kind = AndroidPlatformDirectRecoveryReleaseTerminalKind.StartDeadlineExceeded,
                admittedElapsedMs = 0,
                terminalElapsedMs = 1,
                detail = "injected accepted-never-run",
            ),
        )

        assertEquals(2, submissions)
        assertEquals(1, tasks.size)
        tasks.removeFirst().run()
        assertEquals(1, arms)
        assertTrue(owner.request(2, "generation two completed"))
        assertTrue(tasks.isEmpty())
    }

    @Test
    fun `keyed churn collapses to one bounded broad scan without losing the leader release`() {
        val barrier = barrier(maxDeferredCallbacks = 4)
        val events = mutableListOf<String>()
        barrier.activateForColdLaunch(SESSION_ONE, nowMonotonicMs = 0) {
            events += "leader"
        }
        val overflow = { events += "broad-scan" }

        repeat(20) { index ->
            assertTrue(
                barrier.deferCoalescingIfActive(
                    key = AndroidPlatformDirectRecoveryWorkManagerDeferralKey("same-effect"),
                    onCapacityOverflow = overflow,
                ) { events += "same-$index" },
            )
        }
        assertEquals(2, barrier.deferredCountForTests())

        repeat(10_000) { index ->
            assertTrue(
                barrier.deferCoalescingIfActive(
                    key = AndroidPlatformDirectRecoveryWorkManagerDeferralKey("effect-$index"),
                    onCapacityOverflow = overflow,
                ) { events += "effect-$index" },
            )
        }

        assertTrue(barrier.overflowedForTests())
        assertTrue(barrier.deferredCountForTests() <= 4)
        assertTrue(barrier.resolveTerminal(SESSION_ONE))
        assertEquals(listOf("leader", "broad-scan"), events)
    }

    @Test
    fun `unkeyed callback admission fails closed at the hard capacity`() {
        val barrier = barrier(maxDeferredCallbacks = 2)
        barrier.activateForColdLaunch(SESSION_ONE, nowMonotonicMs = 0) {}
        assertTrue(barrier.deferIfActive {})

        assertThrows(RejectedExecutionException::class.java) {
            barrier.deferIfActive {}
        }

        assertEquals(2, barrier.deferredCountForTests())
        assertTrue(barrier.resolveTerminal(SESSION_ONE))
    }

    @Test
    fun `invalid activation inputs are rejected`() {
        assertThrows(IllegalArgumentException::class.java) { barrier(timeoutMs = 0) }
        val barrier = barrier(timeoutMs = 10)

        assertThrows(IllegalArgumentException::class.java) {
            barrier.activate(" ", nowMonotonicMs = 0)
        }
        assertThrows(IllegalArgumentException::class.java) {
            barrier.activate(SESSION_ONE, nowMonotonicMs = -1)
        }
        assertThrows(IllegalStateException::class.java) {
            barrier.activate(SESSION_ONE, nowMonotonicMs = Long.MAX_VALUE)
        }
    }

    private companion object {
        const val SESSION_ONE = "direct-session-one"
        const val SESSION_TWO = "direct-session-two"

        fun barrier(
            timeoutMs: Long = 100,
            maxDeferredCallbacks: Int = 1_024,
        ) = AndroidPlatformDirectRecoveryWorkManagerBarrier(
            timeoutMs = timeoutMs,
            maxDeferredCallbacks = maxDeferredCallbacks,
        )

        fun queuedDispatcher(
            tasks: ArrayDeque<Runnable>,
        ) = AndroidPlatformDirectRecoveryReleaseDispatcher { _, _, action ->
            tasks.addLast(Runnable(action))
            true
        }
    }
}

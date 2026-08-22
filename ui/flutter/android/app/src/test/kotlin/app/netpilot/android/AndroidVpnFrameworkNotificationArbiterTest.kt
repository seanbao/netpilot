package app.netpilot.android

import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnFrameworkNotificationArbiterTest {
    @Test
    fun `concurrent durable publication is replayed after bootstrap acknowledgement`() {
        val arbiter = AndroidVpnFrameworkNotificationArbiter<Publication>()
        val bootstrap = Publication("bootstrap")
        val durable = Publication("durable")
        val bootstrapEntered = CountDownLatch(1)
        val releaseBootstrap = CountDownLatch(1)
        val published = CopyOnWriteArrayList<Publication>()
        val executor = Executors.newSingleThreadExecutor()
        try {
            val acknowledged = executor.submit<Boolean> {
                arbiter.acknowledge(
                    createBootstrap = { bootstrap },
                    publish = { candidate ->
                        published += candidate
                        if (candidate === bootstrap) {
                            bootstrapEntered.countDown()
                            releaseBootstrap.await(1, TimeUnit.SECONDS)
                        }
                        true
                    },
                    scheduleStabilization = { false },
                )
            }
            assertTrue(bootstrapEntered.await(1, TimeUnit.SECONDS))

            arbiter.prepareForPublication(durable)
            releaseBootstrap.countDown()

            assertTrue(acknowledged.get(1, TimeUnit.SECONDS))
            assertEquals(listOf(bootstrap, durable), published)
        } finally {
            releaseBootstrap.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `existing durable publication suppresses bootstrap creation`() {
        val arbiter = AndroidVpnFrameworkNotificationArbiter<Publication>()
        val durable = Publication("durable")
        var bootstrapCreated = false
        val published = mutableListOf<Publication>()
        arbiter.prepareForPublication(durable)

        val acknowledged = arbiter.acknowledge(
            createBootstrap = {
                bootstrapCreated = true
                Publication("bootstrap")
            },
            publish = { candidate ->
                published += candidate
                true
            },
            scheduleStabilization = { false },
        )

        assertTrue(acknowledged)
        assertFalse(bootstrapCreated)
        assertEquals(listOf(durable), published)
    }

    @Test
    fun `framework rejection stops replay immediately`() {
        val arbiter = AndroidVpnFrameworkNotificationArbiter<Publication>()
        val attempts = mutableListOf<Publication>()

        val acknowledged = arbiter.acknowledge(
            createBootstrap = { Publication("bootstrap") },
            publish = { candidate ->
                attempts += candidate
                false
            },
            scheduleStabilization = { false },
        )

        assertFalse(acknowledged)
        assertEquals(1, attempts.size)
    }

    @Test
    fun `continuous churn is bounded synchronously and schedules exactly one stabilization`() {
        val arbiter = AndroidVpnFrameworkNotificationArbiter<Publication>()
        val published = mutableListOf<Publication>()
        val scheduled = mutableListOf<() -> Unit>()
        var churn = 0

        val acknowledged = arbiter.acknowledge(
            createBootstrap = { Publication("bootstrap") },
            publish = { candidate ->
                published += candidate
                churn += 1
                arbiter.prepareForPublication(Publication("durable-$churn"))
                true
            },
            scheduleStabilization = { replay ->
                scheduled += replay
                true
            },
        )

        assertTrue(acknowledged)
        assertEquals(
            listOf(Publication("bootstrap"), Publication("durable-1")),
            published,
        )
        assertEquals(1, scheduled.size)

        scheduled.single().invoke()

        assertEquals(Publication("durable-2"), published.last())
        assertEquals(3, published.size)
        assertEquals(1, scheduled.size)
    }

    @Test
    fun `forgetting a no-active publication prevents queued replay and later acknowledgement revival`() {
        val arbiter = AndroidVpnFrameworkNotificationArbiter<Publication>()
        val oldTarget = Publication("old-target")
        val scheduled = mutableListOf<() -> Unit>()
        val published = mutableListOf<Publication>()
        var churn = 0
        arbiter.prepareForPublication(oldTarget)
        assertTrue(
            arbiter.acknowledge(
                createBootstrap = { error("old durable publication must suppress bootstrap") },
                publish = { candidate ->
                    published += candidate
                    churn += 1
                    arbiter.prepareForPublication(Publication("old-target-refresh-$churn"))
                    true
                },
                scheduleStabilization = { replay ->
                    scheduled += replay
                    true
                },
            ),
        )
        assertEquals(1, scheduled.size)

        arbiter.forgetLatest()
        val countAfterForget = published.size
        scheduled.single().invoke()

        assertEquals(countAfterForget, published.size)
        val fresh = Publication("fresh-bootstrap")
        assertTrue(
            arbiter.acknowledge(
                createBootstrap = { fresh },
                publish = { candidate ->
                    published += candidate
                    true
                },
                scheduleStabilization = { false },
            ),
        )
        assertEquals(fresh, published.last())
    }

    @Test
    fun `forget is a barrier for an acknowledgement that already entered publication`() {
        val arbiter = AndroidVpnFrameworkNotificationArbiter<Publication>()
        val oldTarget = Publication("old-target")
        val publicationEntered = CountDownLatch(1)
        val releasePublication = CountDownLatch(1)
        val forgetEntered = CountDownLatch(1)
        val forgetFinished = CountDownLatch(1)
        val executor = Executors.newFixedThreadPool(2)
        arbiter.prepareForPublication(oldTarget)
        try {
            val acknowledgement = executor.submit<Boolean> {
                arbiter.acknowledge(
                    createBootstrap = { error("old target is already installed") },
                    publish = {
                        publicationEntered.countDown()
                        releasePublication.await(1, TimeUnit.SECONDS)
                        true
                    },
                    scheduleStabilization = { false },
                )
            }
            assertTrue(publicationEntered.await(1, TimeUnit.SECONDS))
            val forgotten = executor.submit<Publication?> {
                forgetEntered.countDown()
                arbiter.forgetLatest().also { forgetFinished.countDown() }
            }
            assertTrue(forgetEntered.await(1, TimeUnit.SECONDS))
            assertFalse(forgetFinished.await(50, TimeUnit.MILLISECONDS))

            releasePublication.countDown()

            assertTrue(acknowledgement.get(1, TimeUnit.SECONDS))
            assertEquals(oldTarget, forgotten.get(1, TimeUnit.SECONDS))
            assertTrue(forgetFinished.await(1, TimeUnit.SECONDS))
            val fresh = Publication("fresh-bootstrap")
            val published = mutableListOf<Publication>()
            assertTrue(
                arbiter.acknowledge(
                    createBootstrap = { fresh },
                    publish = { candidate ->
                        published += candidate
                        true
                    },
                    scheduleStabilization = { false },
                ),
            )
            assertEquals(listOf(fresh), published)
        } finally {
            releasePublication.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `post-forget observation fences a newer acknowledgement until absence is known`() {
        val arbiter = AndroidVpnFrameworkNotificationArbiter<Publication>()
        val oldTarget = Publication("old-target")
        val observationEntered = CountDownLatch(1)
        val releaseObservation = CountDownLatch(1)
        val acknowledgementStarted = CountDownLatch(1)
        val newerPublicationEntered = CountDownLatch(1)
        val executor = Executors.newFixedThreadPool(2)
        arbiter.prepareForPublication(oldTarget)
        try {
            val observation = executor.submit<String> {
                arbiter.forgetLatestAndRun {
                    observationEntered.countDown()
                    releaseObservation.await(1, TimeUnit.SECONDS)
                    "absent"
                }
            }
            assertTrue(observationEntered.await(1, TimeUnit.SECONDS))
            val fresh = Publication("fresh-bootstrap")
            val acknowledgement = executor.submit<Boolean> {
                acknowledgementStarted.countDown()
                arbiter.acknowledge(
                    createBootstrap = { fresh },
                    publish = {
                        newerPublicationEntered.countDown()
                        true
                    },
                    scheduleStabilization = { false },
                )
            }

            assertTrue(acknowledgementStarted.await(1, TimeUnit.SECONDS))
            assertFalse(newerPublicationEntered.await(50, TimeUnit.MILLISECONDS))
            releaseObservation.countDown()

            assertEquals("absent", observation.get(1, TimeUnit.SECONDS))
            assertTrue(acknowledgement.get(1, TimeUnit.SECONDS))
            assertTrue(newerPublicationEntered.await(1, TimeUnit.SECONDS))
        } finally {
            releaseObservation.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `conditional forget retains an exact disabled receipt but clears proved absence`() {
        val arbiter = AndroidVpnFrameworkNotificationArbiter<Publication>()
        val retained = Publication("retained-exact")
        arbiter.prepareForPublication(retained)

        assertEquals(
            "exact",
            arbiter.runAndForgetLatestWhen(
                block = { "exact" },
                shouldForget = { it == "absent" },
            ),
        )
        val published = mutableListOf<Publication>()
        assertTrue(
            arbiter.acknowledge(
                createBootstrap = { error("exact publication must remain retained") },
                publish = { candidate ->
                    published += candidate
                    true
                },
                scheduleStabilization = { false },
            ),
        )
        assertEquals(listOf(retained), published)

        assertEquals(
            "absent",
            arbiter.runAndForgetLatestWhen(
                block = { "absent" },
                shouldForget = { it == "absent" },
            ),
        )
        val fresh = Publication("fresh-bootstrap")
        assertTrue(
            arbiter.acknowledge(
                createBootstrap = { fresh },
                publish = { candidate ->
                    published += candidate
                    true
                },
                scheduleStabilization = { false },
            ),
        )
        assertEquals(fresh, published.last())
    }

    @Test
    fun `actual bootstrap factory failure is reported before publication and releases acknowledgement fence`() {
        for (failure in listOf(SecurityException("channel denied"), IllegalStateException("notification unavailable"))) {
            val arbiter = AndroidVpnFrameworkNotificationArbiter<Publication>()
            val failures = mutableListOf<Throwable>()
            val published = mutableListOf<Publication>()
            var scheduled = 0
            val acknowledged = arbiter.acknowledge(
                createBootstrap = { throw failure },
                publish = { published += it; true },
                scheduleStabilization = { scheduled += 1; true },
                onBootstrapFailure = failures::add,
            )

            assertFalse(acknowledged)
            assertEquals(1, failures.size)
            assertSame(failure, failures.single())
            assertTrue(published.isEmpty())
            assertEquals(0, scheduled)
            assertNull(forgetWithDeadline(arbiter))

            val fresh = Publication("fresh-after-failed-factory")
            assertTrue(arbiter.acknowledge(
                createBootstrap = { fresh },
                publish = { published += it; true },
                scheduleStabilization = { false },
                onBootstrapFailure = { error("successful factory cannot report failure") },
            ))
            assertEquals(listOf(fresh), published)
            assertSame(fresh, forgetWithDeadline(arbiter))
        }
    }

    @Test
    fun `durable publication installed during failing bootstrap is retained for the next acknowledgement`() {
        val arbiter = AndroidVpnFrameworkNotificationArbiter<Publication>()
        val durable = Publication("durable-during-bootstrap")
        val failure = SecurityException("bootstrap channel denied")
        var reported: Throwable? = null
        var published = 0
        assertFalse(arbiter.acknowledge(
            createBootstrap = {
                // Exact writer-before-factory-failure ordering; this public
                // atomic publication must survive the failed acknowledgement.
                arbiter.prepareForPublication(durable)
                throw failure
            },
            publish = { published += 1; true },
            scheduleStabilization = { error("failed factory cannot schedule replay") },
            onBootstrapFailure = { reported = it },
        ))
        assertSame(failure, reported)
        assertEquals(0, published)

        val values = mutableListOf<Publication>()
        assertTrue(arbiter.acknowledge(
            createBootstrap = { error("retained durable value must suppress factory") },
            publish = { values += it; true },
            scheduleStabilization = { false },
            onBootstrapFailure = { error("existing durable value cannot fail its suppressed factory") },
        ))
        assertEquals(listOf(durable), values)
        assertSame(durable, forgetWithDeadline(arbiter))
    }

    @Test
    fun `publication and later stabilization failures are not relabeled as bootstrap failure`() {
        for (duringPublish in listOf(true, false)) {
            val arbiter = AndroidVpnFrameworkNotificationArbiter<Publication>()
            val failure = IllegalStateException("failure after entering publication")
            var bootstrapFailures = 0
            var publishCalls = 0
            val escaped = assertThrows(IllegalStateException::class.java) {
                arbiter.acknowledge(
                    createBootstrap = { Publication("bootstrap") },
                    publish = {
                        publishCalls += 1
                        if (duringPublish) throw failure
                        arbiter.prepareForPublication(Publication("durable-$publishCalls"))
                        true
                    },
                    scheduleStabilization = { throw failure },
                    onBootstrapFailure = { bootstrapFailures += 1 },
                )
            }
            assertSame(failure, escaped)
            assertEquals(0, bootstrapFailures)
            assertEquals(if (duringPublish) 1 else 2, publishCalls)
            assertTrue(forgetWithDeadline(arbiter) != null)
        }
    }

    private fun forgetWithDeadline(arbiter: AndroidVpnFrameworkNotificationArbiter<Publication>): Publication? {
        val executor = Executors.newSingleThreadExecutor { runnable ->
            Thread(runnable, "notification-ack-fence-test").apply { isDaemon = true }
        }
        return try {
            executor.submit<Publication?> { arbiter.forgetLatest() }.get(1, TimeUnit.SECONDS)
        } finally {
            executor.shutdownNow()
        }
    }

    private data class Publication(val name: String)
}

package app.netpilot.android

import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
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

    private data class Publication(val name: String)
}

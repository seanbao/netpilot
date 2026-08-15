package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnServiceNotificationStartCoordinatorTest {
    @Test
    fun `accepted before action failure retires provisional notification without an owner`() {
        val fixture = Fixture()
        val notification = fixture.notificationStart(1)
        var finalized = 0

        val settlement = fixture.coordinator.fail(1, notification) { finalized += 1 }

        assertEquals(
            AndroidVpnServiceNotificationStartSettlement.StoppedTransientOwner,
            settlement,
        )
        assertEquals(listOf(1), fixture.stopped)
        assertEquals(1, finalized)
        assertFalse(fixture.admission.ownerActive)
    }

    @Test
    fun `accepted before action failure preserves owner before its later finalization`() {
        val fixture = Fixture()
        fixture.durableStart(10)
        val notification = fixture.notificationStart(11)

        val settlement = fixture.coordinator.fail(11, notification) {
            error("retained owner must not use transient cleanup")
        }

        assertEquals(
            AndroidVpnServiceNotificationStartSettlement.PreservedDurableOwner,
            settlement,
        )
        assertTrue(fixture.stopped.isEmpty())
        assertTrue(
            fixture.coordinator.releaseOwnerAndFinalize(10) {
                fixture.durableFinalizations += 1
            },
        )
        assertEquals(listOf(11), fixture.stopped)
        assertEquals(1, fixture.durableFinalizations)
    }

    @Test
    fun `owner release before rejected notification transfers cleanup to exact notification`() {
        val fixture = Fixture()
        fixture.durableStart(20)
        val notification = fixture.notificationStart(21)
        var transientFinalizations = 0

        assertTrue(
            fixture.coordinator.releaseOwnerAndFinalize(20) {
                fixture.durableFinalizations += 1
            },
        )
        assertTrue(fixture.stopped.isEmpty())

        val settlement = fixture.coordinator.fail(21, notification) {
            transientFinalizations += 1
        }

        assertEquals(
            AndroidVpnServiceNotificationStartSettlement.StoppedTransientOwner,
            settlement,
        )
        assertEquals(listOf(21), fixture.stopped)
        assertEquals(0, fixture.durableFinalizations)
        assertEquals(1, transientFinalizations)
    }

    @Test
    fun `transparent completion resumes durable finalizer deferred by its provisional token`() {
        val fixture = Fixture()
        fixture.durableStart(30)
        val notification = fixture.notificationStart(31)
        val lease = fixture.notificationAdmission(31)

        assertTrue(
            fixture.startIds.finalizeIfLatest(30) {
                fixture.admission.releaseDurableOwner()
                fixture.durableFinalizations += 1
            },
        )
        assertTrue(fixture.stopped.isEmpty())

        val settlement = requireNotNull(
            fixture.coordinator.complete(lease, notification) {
                error("transparent completion must resume the durable finalizer")
            },
        )

        assertEquals(
            AndroidVpnServiceNotificationStartSettlement.FinalizedDeferredDurableOwner,
            settlement,
        )
        assertEquals(listOf(31), fixture.stopped)
        assertEquals(1, fixture.durableFinalizations)
        assertFalse(fixture.admission.ownerActive)
    }

    @Test
    fun `concurrent rejection and owner finalization converge without leaking or double cleanup`() {
        val pool = Executors.newFixedThreadPool(2)
        try {
            repeat(100) { iteration ->
                val fixture = Fixture()
                fixture.durableStart(40)
                val notification = fixture.notificationStart(41)
                val ready = CountDownLatch(2)
                val start = CountDownLatch(1)
                var transientFinalizations = 0
                val durable = pool.submit<Boolean> {
                    ready.countDown()
                    start.await(1, TimeUnit.SECONDS)
                    fixture.startIds.finalizeIfLatest(40) {
                        fixture.admission.releaseDurableOwner()
                        fixture.durableFinalizations += 1
                    }
                }
                val rejected = pool.submit<AndroidVpnServiceNotificationStartSettlement> {
                    ready.countDown()
                    start.await(1, TimeUnit.SECONDS)
                    fixture.coordinator.fail(41, notification) {
                        transientFinalizations += 1
                    }
                }
                assertTrue(ready.await(1, TimeUnit.SECONDS))
                start.countDown()

                assertTrue("iteration=$iteration", durable.get(1, TimeUnit.SECONDS))
                assertTrue(
                    "iteration=$iteration settlement=${rejected.get(1, TimeUnit.SECONDS)}",
                    rejected.get(1, TimeUnit.SECONDS) in setOf(
                        AndroidVpnServiceNotificationStartSettlement.PreservedDurableOwner,
                        AndroidVpnServiceNotificationStartSettlement
                            .FinalizedDeferredDurableOwner,
                    ),
                )
                assertEquals("iteration=$iteration", listOf(41), fixture.stopped)
                assertEquals("iteration=$iteration", 1, fixture.durableFinalizations)
                assertEquals("iteration=$iteration", 0, transientFinalizations)
                assertFalse("iteration=$iteration", fixture.admission.ownerActive)
            }
        } finally {
            pool.shutdownNow()
        }
    }

    private class Fixture {
        val stopped = mutableListOf<Int>()
        val admission = AndroidVpnServiceDurableAdmissionGate()
        val startIds = AndroidVpnServiceStartIdFence { startID ->
            stopped += startID
            true
        }
        val coordinator = AndroidVpnServiceNotificationStartCoordinator(admission, startIds)
        var durableFinalizations = 0

        fun durableStart(startID: Int) {
            startIds.withObservedFrameworkStart(startID) {
                startIds.admitValidatedStart(startID)
            }
            requireNotNull(
                coordinator.admitServiceStart(
                    isCurrentService = true,
                    startID = startID,
                    source = AndroidVpnServiceDurableStartSource.DurableDispatch,
                ),
            )
        }

        fun notificationStart(startID: Int): AndroidVpnServiceNotificationStartToken =
            startIds.withObservedFrameworkStart(startID) {
                startIds.admitNotificationStart(startID)
            }

        fun notificationAdmission(startID: Int): AndroidVpnServiceDurableAdmissionLease =
            requireNotNull(
                coordinator.admitServiceStart(
                    isCurrentService = true,
                    startID = startID,
                    source = AndroidVpnServiceDurableStartSource.NotificationStop,
                ),
            )
    }
}

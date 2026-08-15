package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnServiceStartIdFenceTest {
    @Test
    fun `higher start ID preserves foreground composition and resources`() {
        val events = mutableListOf<String>()
        var foregroundReady = true
        var compositionPresent = true
        var resourcesPresent = true
        val fence = AndroidVpnServiceStartIdFence { startId ->
            events += "stop:$startId:false"
            false
        }
        fence.withObservedFrameworkStart(7) { fence.admitValidatedStart(7) }
        fence.withObservedFrameworkStart(8) {}

        val finalized = fence.finalizeIfLatest(7) {
            foregroundReady = false
            compositionPresent = false
            resourcesPresent = false
            events += "finalized"
        }

        assertTrue(finalized)
        assertTrue(foregroundReady)
        assertTrue(compositionPresent)
        assertTrue(resourcesPresent)
        assertEquals(listOf("stop:8:false"), events)
    }

    @Test
    fun `serialized latest start ID finalizes immediately after Android accepts stop`() {
        val events = mutableListOf<String>()
        val fence = AndroidVpnServiceStartIdFence { startId ->
            events += "stop:$startId:true"
            true
        }
        fence.withObservedFrameworkStart(8) { fence.admitValidatedStart(8) }

        val finalized = fence.finalizeIfLatest(8) { events += "finalized" }

        assertTrue(finalized)
        assertEquals(listOf("stop:8:true", "finalized"), events)
    }

    @Test(expected = IllegalArgumentException::class)
    fun `invalid start ID cannot finalize state`() {
        AndroidVpnServiceStartIdFence { true }.finalizeIfLatest(0) {
            error("must not finalize")
        }
    }

    @Test
    fun `malformed newer framework callback is consumed by current valid generation`() {
        val stopped = mutableListOf<Int>()
        val fence = AndroidVpnServiceStartIdFence { startId ->
            stopped += startId
            true
        }
        fence.withObservedFrameworkStart(11) { fence.admitValidatedStart(11) }
        fence.withObservedFrameworkStart(12) {}

        assertTrue(fence.finalizeIfLatest(11) {})
        assertEquals(listOf(12), stopped)
    }

    @Test
    fun `older valid generation cannot consume a newer valid start`() {
        val stopped = mutableListOf<Int>()
        val fence = AndroidVpnServiceStartIdFence { startId ->
            stopped += startId
            startId == 21
        }
        fence.withObservedFrameworkStart(20) { fence.admitValidatedStart(20) }
        fence.withObservedFrameworkStart(21) { fence.admitValidatedStart(21) }

        assertFalse(fence.finalizeIfLatest(20) {})
        assertTrue(fence.finalizeIfLatest(21) {})
        assertEquals(listOf(21), stopped)
    }

    @Test
    fun `unvalidated latest callback can stop without acquiring durable generation`() {
        val stopped = mutableListOf<Int>()
        val fence = AndroidVpnServiceStartIdFence { startId ->
            stopped += startId
            true
        }
        val stoppedLatest = fence.withObservedFrameworkStart(30) {
            fence.stopUnvalidatedIfLatest(30)
        }

        assertTrue(stoppedLatest)
        assertEquals(listOf(30), stopped)
    }

    @Test
    fun `old finalization waits until pending valid ingress is admitted`() {
        val stopped = mutableListOf<Int>()
        val fence = AndroidVpnServiceStartIdFence { startId ->
            stopped += startId
            startId == 41
        }
        fence.withObservedFrameworkStart(40) { fence.admitValidatedStart(40) }
        val ingressEntered = CountDownLatch(1)
        val releaseIngress = CountDownLatch(1)
        val pool = Executors.newFixedThreadPool(2)
        try {
            val ingress = pool.submit {
                fence.withObservedFrameworkStart(41) {
                    ingressEntered.countDown()
                    releaseIngress.await(1, TimeUnit.SECONDS)
                    fence.admitValidatedStart(41)
                }
            }
            assertTrue(ingressEntered.await(1, TimeUnit.SECONDS))
            val oldFinalization = pool.submit<Boolean> { fence.finalizeIfLatest(40) {} }
            assertFalse(oldFinalization.isDone)

            releaseIngress.countDown()
            ingress.get(1, TimeUnit.SECONDS)
            assertFalse(oldFinalization.get(1, TimeUnit.SECONDS))
            assertTrue(stopped.isEmpty())
        } finally {
            releaseIngress.countDown()
            pool.shutdownNow()
        }
    }

    @Test
    fun `old finalization consumes pending malformed framework ID only after rejection`() {
        val stopped = mutableListOf<Int>()
        val fence = AndroidVpnServiceStartIdFence { startId ->
            stopped += startId
            true
        }
        fence.withObservedFrameworkStart(50) { fence.admitValidatedStart(50) }
        val ingressEntered = CountDownLatch(1)
        val releaseIngress = CountDownLatch(1)
        val pool = Executors.newFixedThreadPool(2)
        try {
            val ingress = pool.submit {
                fence.withObservedFrameworkStart(51) {
                    ingressEntered.countDown()
                    releaseIngress.await(1, TimeUnit.SECONDS)
                }
            }
            assertTrue(ingressEntered.await(1, TimeUnit.SECONDS))
            val oldFinalization = pool.submit<Boolean> { fence.finalizeIfLatest(50) {} }
            assertFalse(oldFinalization.isDone)

            releaseIngress.countDown()
            ingress.get(1, TimeUnit.SECONDS)
            assertTrue(oldFinalization.get(1, TimeUnit.SECONDS))
            assertEquals(listOf(51), stopped)
        } finally {
            releaseIngress.countDown()
            pool.shutdownNow()
        }
    }

    @Test
    fun `transparent notification blocks old finalization only until exact resolution`() {
        val stopped = mutableListOf<Int>()
        var finalized = false
        val fence = AndroidVpnServiceStartIdFence { startId ->
            stopped += startId
            true
        }
        fence.withObservedFrameworkStart(60) { fence.admitValidatedStart(60) }
        val notification = fence.withObservedFrameworkStart(61) {
            fence.admitNotificationStart(61)
        }

        assertTrue(fence.finalizeIfLatest(60) { finalized = true })
        assertTrue(stopped.isEmpty())
        assertFalse(finalized)
        assertEquals(
            AndroidVpnServiceNotificationStartResolution.ResolvedAndFinalizedDurableOwner,
            fence.resolveNotificationStart(notification),
        )
        assertTrue(finalized)
        assertEquals(listOf(61), stopped)
    }

    @Test
    fun `only latest of two owner-free notifications stops transient Service`() {
        val stopped = mutableListOf<Int>()
        val finalized = mutableListOf<Int>()
        val fence = AndroidVpnServiceStartIdFence { startId ->
            stopped += startId
            true
        }
        val first = fence.withObservedFrameworkStart(70) {
            fence.admitNotificationStart(70)
        }
        val second = fence.withObservedFrameworkStart(71) {
            fence.admitNotificationStart(71)
        }

        assertEquals(
            AndroidVpnServiceOwnerFreeNotificationFinalization.Consumed,
            fence.finalizeOwnerFreeNotification(first) { finalized += 70 },
        )
        assertTrue(stopped.isEmpty())
        assertEquals(
            AndroidVpnServiceOwnerFreeNotificationFinalization.Finalized,
            fence.finalizeOwnerFreeNotification(second) { finalized += 71 },
        )
        assertEquals(listOf(71), stopped)
        assertEquals(listOf(71), finalized)
    }

    @Test
    fun `promoted notification supersedes old durable completion`() {
        val stopped = mutableListOf<Int>()
        val fence = AndroidVpnServiceStartIdFence { startId ->
            stopped += startId
            startId == 81
        }
        fence.withObservedFrameworkStart(80) { fence.admitValidatedStart(80) }
        val notification = fence.withObservedFrameworkStart(81) {
            fence.admitNotificationStart(81)
        }

        assertTrue(fence.promoteNotificationStart(notification))
        assertFalse(fence.finalizeIfLatest(80) {})
        assertTrue(fence.finalizeIfLatest(81) {})
        assertEquals(listOf(81), stopped)
    }

    @Test
    fun `newer durable start prevents older owner-free notification from stopping it`() {
        val stopped = mutableListOf<Int>()
        val fence = AndroidVpnServiceStartIdFence { startId ->
            stopped += startId
            true
        }
        val notification = fence.withObservedFrameworkStart(90) {
            fence.admitNotificationStart(90)
        }
        fence.withObservedFrameworkStart(91) { fence.admitValidatedStart(91) }

        assertEquals(
            AndroidVpnServiceOwnerFreeNotificationFinalization.Consumed,
            fence.finalizeOwnerFreeNotification(notification) {},
        )
        assertTrue(stopped.isEmpty())
        assertTrue(fence.finalizeIfLatest(91) {})
        assertEquals(listOf(91), stopped)
    }

    @Test
    fun `forged or already resolved notification token cannot mutate start fence`() {
        val fence = AndroidVpnServiceStartIdFence { true }
        val token = fence.withObservedFrameworkStart(100) {
            fence.admitNotificationStart(100)
        }

        assertEquals(
            AndroidVpnServiceNotificationStartResolution.NotPending,
            fence.resolveNotificationStart(AndroidVpnServiceNotificationStartToken(100)),
        )
        assertEquals(
            AndroidVpnServiceNotificationStartResolution.Resolved,
            fence.resolveNotificationStart(token),
        )
        assertFalse(fence.promoteNotificationStart(token))
        assertEquals(
            AndroidVpnServiceOwnerFreeNotificationFinalization.NotPending,
            fence.finalizeOwnerFreeNotification(token) {},
        )
    }

    @Test
    fun `durable finalizer retries after framework-only newer start enters ingress`() {
        val stopped = mutableListOf<Int>()
        var finalized = false
        val fence = AndroidVpnServiceStartIdFence { startId ->
            stopped += startId
            startId >= 2
        }
        fence.withObservedFrameworkStart(1) { fence.admitValidatedStart(1) }

        assertTrue(fence.finalizeIfLatest(1) { finalized = true })
        assertFalse(finalized)
        assertEquals(listOf(1), stopped)

        fence.withObservedFrameworkStart(2) {
            // Models a malformed callback which grants no newer durable generation.
        }

        assertTrue(finalized)
        assertEquals(listOf(1, 2), stopped)
    }

    @Test
    fun `owner-free notification retains cleanup when framework has unseen newer start`() {
        val stopped = mutableListOf<Int>()
        var finalized = false
        val fence = AndroidVpnServiceStartIdFence { startId ->
            stopped += startId
            startId >= 2
        }
        val notification = fence.withObservedFrameworkStart(1) {
            fence.admitNotificationStart(1)
        }

        assertEquals(
            AndroidVpnServiceOwnerFreeNotificationFinalization.Deferred,
            fence.finalizeOwnerFreeNotification(notification) { finalized = true },
        )
        assertFalse(finalized)
        assertEquals(listOf(1), stopped)

        fence.withObservedFrameworkStart(2) {}

        assertTrue(finalized)
        assertEquals(listOf(1, 2), stopped)
    }

    @Test
    fun `transparent notification keeps deferred owner finalizer after stop is rejected`() {
        val stopped = mutableListOf<Int>()
        var finalized = false
        val fence = AndroidVpnServiceStartIdFence { startId ->
            stopped += startId
            startId >= 3
        }
        fence.withObservedFrameworkStart(1) { fence.admitValidatedStart(1) }
        val notification = fence.withObservedFrameworkStart(2) {
            fence.admitNotificationStart(2)
        }

        assertTrue(fence.finalizeIfLatest(1) { finalized = true })
        assertEquals(
            AndroidVpnServiceNotificationStartResolution.Resolved,
            fence.resolveNotificationStart(notification),
        )
        assertFalse(finalized)
        assertEquals(listOf(2), stopped)

        fence.withObservedFrameworkStart(3) {}

        assertTrue(finalized)
        assertEquals(listOf(2, 3), stopped)
    }
}

package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException

class AndroidVpnStatusTrackerTest {
    private var now = 1_000L
    private fun tracker(maxEvents: Int = AndroidVpnStatusTracker.DEFAULT_MAX_EVENTS): AndroidVpnStatusTracker {
        return AndroidVpnStatusTracker(clock = { now }, maxEvents = maxEvents)
    }

    @Test
    fun committedRunningWithoutStartupPublishesElapsedTimeAndKeepsItOnReload() {
        val tracker = tracker()
        tracker.setStatus(AndroidVpnLifecycleStatus.Running, "VPN running")
        assertEquals(0L, tracker.snapshot().activeElapsedMs)
        now += 1_200
        tracker.setStatus(AndroidVpnLifecycleStatus.Running, "VPN running")
        now += 1_500
        val runtime = AndroidTunnelStatusProjector.runtime(
            AndroidVpnStatusSnapshotBuilder.build(
                tracker = tracker.snapshot(),
                runtime = AndroidVpnServiceRuntimeSnapshot(
                    serviceActive = true,
                    tunActive = true,
                    commandServerActive = true,
                    runtimeMonitorActive = false,
                    selfExcludedFromVpn = true,
                    activeTunnelSnapshotSaved = true,
                ),
                runtimeMonitorStatus = null,
            ),
        )
        assertTrue(runtime.hasActiveElapsedMs())
        assertEquals(1_000L, runtime.activeSinceUnixMs)
        assertEquals(2_700L, runtime.activeElapsedMs)
    }

    @Test
    fun firstRunningExcludesPermissionAndStartupAndReconnectDoesNotInheritTime() {
        val tracker = tracker()
        tracker.waitingForPermission("profile", 39100)
        now += 500
        tracker.beginTunnelStart(SESSION_REF)
        now += 2_000
        tracker.setStatus(AndroidVpnLifecycleStatus.Running, "VPN running")
        assertEquals(3_500L, tracker.snapshot().activeSinceUnixMs)
        for (end in listOf(AndroidVpnLifecycleStatus.Stopped, AndroidVpnLifecycleStatus.Failed)) {
            now += 20_000
            tracker.setStatus(end, end.wireValue)
            if (end == AndroidVpnLifecycleStatus.Stopped) {
                assertEquals(null, tracker.snapshot().activeElapsedMs)
            }
            now += 500
            tracker.setStatus(AndroidVpnLifecycleStatus.Running, "VPN running")
            assertEquals(now, tracker.snapshot().activeSinceUnixMs)
            now += 750
            assertEquals(750L, tracker.snapshot().activeElapsedMs)
        }
    }

    @Test
    fun beginStartRequestSetsStatusProfileAndGeneration() {
        val tracker = tracker()

        val generation = tracker.beginStartRequest("profile-1", 39100, SESSION_REF)
        now += 250
        val status = tracker.snapshot(now)

        assertEquals(1L, generation)
        assertEquals(AndroidVpnLifecycleStatus.Starting, status.lifecycle)
        assertEquals(AndroidVpnTransitionPhase.RequestingHostRuntime, status.transition)
        assertEquals(AndroidVpnStatusTracker.START_REQUEST_MESSAGE, tracker.currentMessage)
        assertEquals("profile-1", tracker.currentProfileID)
        assertEquals(39100, status.controlPort)
        assertEquals(1_000L, status.activeSinceUnixMs)
        assertEquals(1_000L, status.transitionStartedUnixMs)
        assertEquals(250L, status.activeElapsedMs)
        assertEquals(250L, status.transitionElapsedMs)
        assertEquals(AndroidVpnStatusTracker.START_REQUEST_TIMEOUT_MS, status.transitionTimeoutMs)
        assertTrue(tracker.isCurrentStartRequest(generation))
    }

    @Test
    fun staleStartRequestsAreRejectedAfterInvalidation() {
        val tracker = tracker()
        val generation = tracker.beginStartRequest("profile-1", 39100, SESSION_REF)

        tracker.invalidatePendingStarts()

        assertFalse(tracker.isCurrentStartRequest(generation))
    }

    @Test
    fun oldRuntimeCleanupCannotInvalidateNewerSessionStartRequest() {
        val tracker = tracker()
        val oldRef = AndroidTunnelSessionRef("b".repeat(64), 1)
        val oldTunnelGeneration = tracker.beginTunnelStart(oldRef)
        val newRequestGeneration = tracker.beginStartRequest("profile-b", 39101, SESSION_REF)

        tracker.invalidatePendingStartsFor(setOf(oldRef))

        assertFalse(tracker.isCurrentTunnelStart(oldTunnelGeneration))
        assertTrue(tracker.isCurrentStartRequest(newRequestGeneration))
        assertEquals(SESSION_REF, tracker.pendingSessionRef(AndroidVpnStartupTimeout.StartRequest))
    }

    @Test
    fun sameSessionReconciliationRequestIsNewerThanOldServiceAdmission() {
        val tracker = tracker()
        val oldAdmission = tracker.beginStartRequest("profile-a", 39100, SESSION_REF)
        assertTrue(tracker.consumeStartRequest(oldAdmission))
        tracker.beginTunnelStart(SESSION_REF)

        val reconciliation = tracker.beginStartRequest("profile-a", 39100, SESSION_REF)

        assertTrue(tracker.hasPendingStartNewerThan(oldAdmission))
        tracker.invalidatePendingStartsFor(emptySet())
        assertTrue(tracker.isCurrentStartRequest(reconciliation))
    }

    @Test
    fun beginTunnelStartUsesSeparateGenerationAndTimeout() {
        val tracker = tracker()
        tracker.beginStartRequest("profile-1", 39100, SESSION_REF)

        val generation = tracker.beginTunnelStart(SESSION_REF)
        now += AndroidVpnStatusTracker.START_TUNNEL_TIMEOUT_MS - 1

        assertEquals(null, tracker.nextPendingTimeout(now))
        assertTrue(tracker.isCurrentTunnelStart(generation))

        now += 1

        assertEquals(AndroidVpnStartupTimeout.TunnelStart, tracker.nextPendingTimeout(now))
    }

    @Test
    fun startRequestTimeoutSetsStableErrorAndEvent() {
        val tracker = tracker()
        tracker.beginStartRequest("profile-1", 39100, SESSION_REF)
        now += AndroidVpnStatusTracker.START_REQUEST_TIMEOUT_MS

        assertEquals(AndroidVpnStartupTimeout.StartRequest, tracker.nextPendingTimeout(now))
        tracker.markStartRequestTimedOut()

        val status = tracker.snapshot(now)
        assertEquals(AndroidVpnLifecycleStatus.Failed, status.lifecycle)
        assertEquals(AndroidVpnTransitionPhase.Idle, status.transition)
        assertEquals(AndroidVpnStatusTracker.startRequestTimeoutMessage(), tracker.currentMessage)
        assertEquals(
            listOf(
                AndroidVpnRuntimeEventKind.LifecycleChanged to
                    AndroidVpnStatusTracker.START_REQUEST_MESSAGE,
                AndroidVpnRuntimeEventKind.RuntimeFailed to
                    AndroidVpnStatusTracker.startRequestTimeoutMessage(),
                AndroidVpnRuntimeEventKind.StartTimedOut to "start request watchdog fired",
            ),
            status.events.map { it.kind to it.detail },
        )
    }

    @Test
    fun stopWithoutServiceCancelsPendingStartAndClearsProfileWhenMarkedStopped() {
        val tracker = tracker()
        tracker.beginStartRequest("profile-1", 39100, SESSION_REF)

        val stoppedMessage = tracker.stopWithoutServiceMessage()
        tracker.setStatus(AndroidVpnLifecycleStatus.Stopped, stoppedMessage)

        val status = tracker.snapshot(now)
        assertEquals(AndroidVpnLifecycleStatus.Stopped, status.lifecycle)
        assertEquals("start cancelled", tracker.currentMessage)
        assertEquals("", tracker.currentProfileID)
        assertEquals(null, status.controlPort)
    }

    @Test
    fun repeatedStopDoesNotAdvanceCleanupStatusRevision() {
        val tracker = tracker()

        tracker.markStopping()
        val firstRevision = tracker.currentMutationRevision()
        tracker.markStopping()

        assertEquals(firstRevision, tracker.currentMutationRevision())
        assertEquals("stopping", tracker.currentStatus)
        assertEquals(AndroidVpnStatusTracker.STOPPING_MESSAGE, tracker.currentMessage)
    }

    @Test
    fun eventLogKeepsMostRecentEntriesOnly() {
        val tracker = tracker(maxEvents = 3)

        tracker.recordEvent("one")
        now += 1
        tracker.recordEvent("two")
        now += 1
        tracker.recordEvent("three")
        now += 1
        tracker.recordEvent("four")

        assertEquals(
            listOf(
                1_001L to "two",
                1_002L to "three",
                1_003L to "four",
            ),
            tracker.snapshot(now).events.map { it.observedUnixMs to it.detail },
        )
    }

    @Test
    fun consumingDeliveredStartRequestIsAtomicAndCannotBeReplayed() {
        val tracker = tracker()
        val generation = tracker.beginStartRequest("profile-1", 39100, SESSION_REF)

        assertTrue(tracker.consumeStartRequest(generation))
        assertFalse(tracker.consumeStartRequest(generation))
        assertFalse(tracker.isCurrentStartRequest(generation))
        tracker.beginTunnelStart(SESSION_REF)
        assertEquals(SESSION_REF, tracker.pendingSessionRef(AndroidVpnStartupTimeout.TunnelStart))
        assertEquals(null, tracker.pendingSessionRef(AndroidVpnStartupTimeout.StartRequest))
    }

    @Test
    fun permissionTransitionPublishesProfileAndStatusAsOneSnapshot() {
        val transitionEntered = CountDownLatch(1)
        val releaseTransition = CountDownLatch(1)
        var clockCalls = 0
        val tracker = AndroidVpnStatusTracker(
            clock = {
                clockCalls += 1
                if (clockCalls > 1) {
                    transitionEntered.countDown()
                    check(releaseTransition.await(2, TimeUnit.SECONDS))
                }
                1_000L
            },
        )
        val executor = Executors.newFixedThreadPool(2)
        try {
            val transition = executor.submit {
                tracker.waitingForPermission("profile-atomic", 39_100)
            }
            assertTrue(transitionEntered.await(2, TimeUnit.SECONDS))

            val snapshot = executor.submit<AndroidVpnTrackerSnapshot> { tracker.snapshot(1_000L) }
            try {
                snapshot.get(100, TimeUnit.MILLISECONDS)
                throw AssertionError("snapshot must wait for the in-flight transition")
            } catch (_: TimeoutException) {
                // Expected: both methods share the exact tracker monitor.
            }

            releaseTransition.countDown()
            transition.get(2, TimeUnit.SECONDS)
            val published = snapshot.get(2, TimeUnit.SECONDS)
            assertEquals(AndroidVpnLifecycleStatus.AwaitingAuthorization, published.lifecycle)
            assertEquals(AndroidVpnTransitionPhase.AwaitingAuthorization, published.transition)
            assertEquals("profile-atomic", tracker.currentProfileID)
            assertEquals(39_100, published.controlPort)
        } finally {
            releaseTransition.countDown()
            executor.shutdownNow()
        }
    }

    private companion object {
        val SESSION_REF = AndroidTunnelSessionRef("a".repeat(64), 1)
    }
}

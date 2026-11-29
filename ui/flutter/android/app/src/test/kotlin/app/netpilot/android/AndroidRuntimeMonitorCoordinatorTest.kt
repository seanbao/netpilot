package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference

class AndroidRuntimeMonitorCoordinatorTest {
    @Test fun `overlapping telemetry reads return only the last sample from the requested owner and producer`() {
        val polls = AndroidTelemetryPolls()
        val first = mapOf("producerEpoch" to "first", "capturedMs" to 1)
        val second = mapOf("producerEpoch" to "second", "capturedMs" to 2)
        fun poll(epoch: String) =
            polls.read(epoch) { error("started a concurrent native read") }
        assertEquals(first, polls.read("first") {
            assertNull(poll("first"))
            first
        })
        assertEquals(second, polls.read("second") {
            assertSame(first, poll("first"))
            assertNull(poll("second"))
            assertNull(poll(""))
            second
        })
    }

    @Test fun `bulk close cannot mutate a stopped or replacement producer even in the same session`() {
        val coordinator = MonitorCoordinatorFixture().coordinator
        val request = request()
        val artifact = requireNotNull(request.artifactOwner)
        val owner = AndroidLiveConnectionRequest(request.profileID, artifact.sessionCursor.ref,
            artifact.sessionCursor.revision, artifact.artifact.configSHA256)
        val epochs = mutableListOf<String>()
        val partial = AndroidCloseAllConnectionsResult("partial", 1, 1)
        fun close(epoch: String) = coordinator.closeAllConnections(owner, epoch) {
            epochs += it
            partial
        }
        assertEquals(AndroidCloseAllConnectionsResult.Error, close("monitor-1"))
        coordinator.startOrReplace(request)
        assertEquals(partial, close("monitor-1"))
        coordinator.startOrReplace(request)
        assertEquals(AndroidCloseAllConnectionsResult.Error, close("monitor-1"))
        assertEquals(partial, close("monitor-2"))
        coordinator.stop()
        assertEquals(AndroidCloseAllConnectionsResult.Error, close("monitor-2"))
        assertEquals(listOf("monitor-1", "monitor-2"), epochs)
    }

    @Test
    fun validRequestCreatesStartsAndDelegatesStatus() {
        val fixture = MonitorCoordinatorFixture()

        val lease = fixture.coordinator.startOrReplace(request())

        assertNotNull(lease)
        assertEquals(1L, lease?.id)
        assertTrue(fixture.coordinator.active)
        assertEquals(listOf("create:profile-1:39100", "monitor-1:start"), fixture.events)
        assertEquals(runtimeMonitorSnapshot(1), fixture.coordinator.statusSnapshot())
    }

    @Test
    fun `RoutePlan refresh is delegated only to the current matching profile`() {
        val fixture = MonitorCoordinatorFixture()
        fixture.coordinator.startOrReplace(request(profileID = "profile-1"))
        val version = AndroidCoreStateVersion("s1:${"a".repeat(32)}", 7)

        assertFalse(
            fixture.coordinator.requestRoutePlanSnapshotRefresh("profile-2", version),
        )
        assertTrue(
            fixture.coordinator.requestRoutePlanSnapshotRefresh("profile-1", version),
        )
        assertEquals(listOf(version), fixture.created.single().routePlanRefreshes)
    }

    @Test
    fun invalidRequestStopsExistingMonitorAndDoesNotCreateNewOne() {
        val fixture = MonitorCoordinatorFixture()
        fixture.coordinator.startOrReplace(request())
        fixture.events.clear()

        val lease = fixture.coordinator.startOrReplace(
            AndroidRuntimeMonitorRequest(profileID = "", clashPort = 0),
        )

        assertNull(lease)
        assertFalse(fixture.coordinator.active)
        assertEquals(listOf("monitor-1:stop"), fixture.events)
        assertEquals(1, fixture.created.size)
        assertNull(fixture.coordinator.statusSnapshot())
    }

    @Test
    fun replacingMonitorStopsPreviousBeforeStartingNextAndAdvancesLease() {
        val fixture = MonitorCoordinatorFixture()
        val ref = AndroidTunnelSessionRef("a".repeat(64), 1)
        val first = requireNotNull(
            fixture.coordinator.startOrReplace(request(profileID = "profile-1", sessionRef = ref)),
        )
        fixture.events.clear()

        val second = requireNotNull(
            fixture.coordinator.startOrReplace(request(profileID = "profile-2", sessionRef = ref)),
        )

        assertEquals(1L, first.id)
        assertEquals(2L, second.id)
        assertEquals(ref, first.sessionRef)
        assertEquals(ref, second.sessionRef)
        assertEquals(
            listOf(
                "monitor-1:stop",
                "create:profile-2:39100",
                "monitor-2:start",
            ),
            fixture.events,
        )
        assertEquals(runtimeMonitorSnapshot(2), fixture.coordinator.statusSnapshot())
    }

    @Test
    fun replacementCannotOvertakeAStopThatFailedPhysicalExitProof() {
        val stopFailure = IllegalStateException("connection thread still running")
        val fixture = MonitorCoordinatorFixture(stopFailure = stopFailure)
        fixture.coordinator.startOrReplace(request(profileID = "old"))
        fixture.events.clear()

        val failure = runCatching {
            fixture.coordinator.startOrReplace(request(profileID = "replacement"))
        }.exceptionOrNull()

        assertSame(stopFailure, failure)
        assertFalse(fixture.coordinator.active)
        assertEquals(listOf("monitor-1:stop"), fixture.events)
        assertEquals(1, fixture.created.size)
    }

    @Test
    fun startFailureStopsFailedMonitorAndLeavesCoordinatorInactive() {
        val failure = IllegalStateException("boom")
        val fixture = MonitorCoordinatorFixture(startFailure = failure)

        val lease = fixture.coordinator.startOrReplace(request())

        assertNull(lease)
        assertFalse(fixture.coordinator.active)
        assertEquals(
            listOf(
                "create:profile-1:39100",
                "monitor-1:start",
                "monitor-1:stop",
            ),
            fixture.events,
        )
        assertEquals(listOf("runtime monitor start failed: boom"), fixture.errorLogs.map { it.first })
        assertNull(fixture.coordinator.statusSnapshot())
    }

    @Test
    fun startFailurePropagatesWhenItsExactPhysicalStopCannotBeProved() {
        val startFailure = IllegalStateException("start failed")
        val stopFailure = IllegalStateException("connection thread still running")
        val fixture = MonitorCoordinatorFixture(
            startFailure = startFailure,
            stopFailure = stopFailure,
        )

        val observed = runCatching {
            fixture.coordinator.startOrReplace(request())
        }.exceptionOrNull()
        val lease = AndroidRuntimeMonitorLease(
            id = 1L,
            sessionRef = AndroidTunnelSessionRef("1".repeat(64), 1),
        )

        assertSame(startFailure, observed)
        assertEquals(listOf(stopFailure), observed?.suppressed?.toList())
        assertTrue(fixture.coordinator.cleanupPending)
        assertTrue(fixture.coordinator.resourceOwned)
        assertTrue(fixture.coordinator.hasRetiringReceipt(lease))
        assertFalse(fixture.coordinator.hasCompletedStopReceipt(lease))
        assertFalse(fixture.coordinator.stopExact(lease))
    }

    @Test
    fun creationLaunchAndAcknowledgementShareOneElapsedBudget() {
        for (ackCost in listOf(3L, 4L)) {
            var now = 45L
            var stopped = false
            val coordinator = AndroidRuntimeMonitorCoordinator(
                connectionStartTimeoutMs = 10, monotonicMs = { now },
                createMonitor = { _, _ ->
                    now += 2
                    object : AndroidRuntimeMonitorHandle {
                        override fun start() { now += 5 }
                        override fun awaitConnected(timeoutMs: Long): Boolean {
                            assertEquals(3, timeoutMs)
                            now += ackCost
                            return true
                        }
                        override fun stop() { stopped = true }
                    }
                },
            )
            assertEquals(ackCost == 3L, coordinator.startOrReplace(request()) != null)
            assertEquals(ackCost > 3L, stopped)
        }
    }

    @Test
    fun missingConnectedAcknowledgementFailsClosedAndStopsCandidate() {
        val events = mutableListOf<String>()
        val coordinator = AndroidRuntimeMonitorCoordinator(
            createMonitor = { _, _ ->
                object : AndroidRuntimeMonitorHandle {
                    override val active: Boolean = false

                    override fun start() {
                        events += "start"
                    }

                    override fun awaitConnected(timeoutMs: Long): Boolean {
                        assertEquals(7L, timeoutMs)
                        events += "await"
                        return false
                    }

                    override fun stop() {
                        events += "stop"
                    }
                }
            },
            connectionStartTimeoutMs = 7L,
            monotonicMs = { 100L },
        )

        assertNull(coordinator.startOrReplace(request()))
        assertFalse(coordinator.active)
        assertEquals(listOf("start", "await", "stop"), events)
    }

    @Test
    fun connectionFailurePublishedDuringStartAlreadyHasClaimableLease() {
        val fixture = MonitorCoordinatorFixture(failureDuringStart = "immediate EOF")

        val lease = requireNotNull(fixture.coordinator.startOrReplace(request()))

        assertEquals(listOf(AndroidRuntimeMonitorFailure(lease, "immediate EOF")), fixture.failures)
        assertFalse(fixture.coordinator.active)
        assertEquals(
            lease,
            fixture.coordinator.claimFailureAndStop(lease)?.detached?.lease,
        )
    }

    @Test
    fun ownerClaimedDuringStartStopsTheLateDetachedHandle() {
        var stopCalls = 0
        lateinit var coordinator: AndroidRuntimeMonitorCoordinator
        coordinator = AndroidRuntimeMonitorCoordinator(
            createMonitor = { _, callbacks ->
                object : AndroidRuntimeMonitorHandle {
                    override fun start() {
                        callbacks.onConnectionFailed("immediate EOF")
                    }

                    override fun stop() {
                        stopCalls += 1
                    }
                }
            },
            onConnectionFailed = { failure ->
                assertNotNull(coordinator.claimFailureAndStop(failure.lease))
            },
        )

        val lease = coordinator.startOrReplace(request())

        assertNull(lease)
        assertFalse(coordinator.active)
        assertEquals(1, stopCalls)
    }

    @Test
    fun ownerClaimedDuringStartCannotHideItsRetainedStopReceipt() {
        val stopCalls = AtomicInteger()
        val claim = AtomicReference<AndroidRuntimeMonitorFailureClaim>()
        lateinit var coordinator: AndroidRuntimeMonitorCoordinator
        coordinator = AndroidRuntimeMonitorCoordinator(
            createMonitor = { _, callbacks ->
                object : AndroidRuntimeMonitorHandle {
                    override fun start() {
                        callbacks.onConnectionFailed("immediate EOF")
                    }

                    override fun stop() {
                        if (stopCalls.incrementAndGet() == 1) {
                            error("connection thread still running")
                        }
                    }
                }
            },
            onConnectionFailed = { failure ->
                claim.set(coordinator.claimFailureAndStop(failure.lease))
            },
        )

        val observed = runCatching {
            coordinator.startOrReplace(request())
        }.exceptionOrNull()
        val lease = AndroidRuntimeMonitorLease(
            id = 1L,
            sessionRef = AndroidTunnelSessionRef("1".repeat(64), 1),
        )

        assertNotNull(observed)
        assertNotNull(claim.get().stopFailure)
        assertTrue(coordinator.cleanupPending)
        assertTrue(coordinator.hasRetiringReceipt(lease))
        assertTrue(coordinator.stopExact(lease))
        assertEquals(2, stopCalls.get())
        assertFalse(coordinator.resourceOwned)
    }

    @Test
    fun stopIsIdempotent() {
        val fixture = MonitorCoordinatorFixture()
        fixture.coordinator.startOrReplace(request())
        fixture.events.clear()

        fixture.coordinator.stop()
        fixture.coordinator.stop()

        assertFalse(fixture.coordinator.active)
        assertEquals(listOf("monitor-1:stop"), fixture.events)
    }

    @Test
    fun asynchronouslyInactiveHandleIsNotReportedActiveButKeepsDiagnostics() {
        val fixture = MonitorCoordinatorFixture()
        fixture.coordinator.startOrReplace(request())

        fixture.created.single().becomeInactiveWithoutCallback()

        assertFalse(fixture.coordinator.active)
        assertEquals(runtimeMonitorSnapshot(1), fixture.coordinator.statusSnapshot())
    }

    @Test
    fun exactSessionStopRejectsForeignSessionAndStopsAcceptedSession() {
        val fixture = MonitorCoordinatorFixture()
        val refA = AndroidTunnelSessionRef("a".repeat(64), 1)
        val refB = AndroidTunnelSessionRef("b".repeat(64), 2)
        val lease = requireNotNull(fixture.coordinator.startOrReplace(request(sessionRef = refA)))
        fixture.events.clear()

        assertTrue(fixture.coordinator.stopForSessions(setOf(refB)))
        assertTrue(fixture.coordinator.active)
        assertTrue(fixture.coordinator.stopForSessions(setOf(refA)))

        assertFalse(fixture.coordinator.active)
        assertFalse(fixture.coordinator.resourceOwned)
        assertFalse(fixture.coordinator.hasRetiringReceipt(lease))
        assertEquals(listOf("monitor-1:stop"), fixture.events)
    }

    @Test
    fun exactLeaseStopRejectsEveryOtherLeaseEvenForSameSession() {
        val fixture = MonitorCoordinatorFixture()
        val ref = AndroidTunnelSessionRef("a".repeat(64), 1)
        val lease = requireNotNull(fixture.coordinator.startOrReplace(request(sessionRef = ref)))
        val stale = AndroidRuntimeMonitorLease(lease.id + 1, ref)

        assertFalse(fixture.coordinator.stopExact(stale))
        assertTrue(fixture.coordinator.active)
        assertTrue(fixture.coordinator.stopExact(lease))
        assertTrue(fixture.coordinator.stopExact(lease))
        assertFalse(fixture.coordinator.active)
        assertTrue(fixture.coordinator.hasCompletedStopReceipt(lease))
        assertEquals(1, fixture.events.count { it == "monitor-1:stop" })
    }

    @Test
    fun lateFailureFromReplacedMonitorWithSameSessionCannotFenceCurrentLease() {
        val fixture = MonitorCoordinatorFixture()
        val ref = AndroidTunnelSessionRef("a".repeat(64), 1)
        val oldLease = requireNotNull(
            fixture.coordinator.startOrReplace(request(profileID = "old", sessionRef = ref)),
        )
        val old = fixture.created.single()
        val currentLease = requireNotNull(
            fixture.coordinator.startOrReplace(request(profileID = "new", sessionRef = ref)),
        )
        val current = fixture.created.last()

        old.emitConnectionFailed("stale failure")

        assertEquals(emptyList<AndroidRuntimeMonitorFailure>(), fixture.failures)
        assertNull(fixture.coordinator.claimFailureAndStop(oldLease))
        assertTrue(currentLease.id > oldLease.id)
        assertTrue(fixture.coordinator.isCurrentActive(currentLease))
        assertTrue(fixture.coordinator.active)
        assertFalse(old.active)
        assertTrue(current.active)
    }

    @Test
    fun currentFailurePublishesOnceAndRequiresExactActorClaim() {
        val fixture = MonitorCoordinatorFixture()
        val ref = AndroidTunnelSessionRef("a".repeat(64), 1)
        val lease = requireNotNull(fixture.coordinator.startOrReplace(request(sessionRef = ref)))
        val monitor = fixture.created.single()

        monitor.emitConnectionFailed("stream EOF")
        monitor.emitConnectionFailed("duplicate EOF")

        assertFalse(fixture.coordinator.active)
        assertEquals(
            listOf(AndroidRuntimeMonitorFailure(lease, "stream EOF")),
            fixture.failures,
        )
        assertNull(
            fixture.coordinator.claimFailureAndStop(
                AndroidRuntimeMonitorLease(lease.id + 1, ref),
            ),
        )
        val claimed = fixture.coordinator.claimFailureAndStop(lease)
        assertEquals(lease, claimed?.detached?.lease)
        assertSame(monitor, claimed?.detached?.monitor)
        assertNull(fixture.coordinator.claimFailureAndStop(lease))
        assertTrue(fixture.coordinator.stopExact(lease))
        assertTrue(fixture.coordinator.hasCompletedStopReceipt(lease))
        assertNull(fixture.coordinator.statusSnapshot())
    }

    @Test
    fun failedExactStopRetainsHandleAndSuccessfulRetryUnblocksReplacement() {
        val stopFailuresRemaining = AtomicInteger(1)
        val events = mutableListOf<String>()
        val coordinator = AndroidRuntimeMonitorCoordinator(
            createMonitor = { request, _ ->
                object : AndroidRuntimeMonitorHandle {
                    override fun start() {
                        events += "${request.profileID}:start"
                    }

                    override fun stop() {
                        events += "${request.profileID}:stop"
                        val previous = stopFailuresRemaining.getAndUpdate { value ->
                            (value - 1).coerceAtLeast(0)
                        }
                        if (previous > 0) {
                            error("injected stop failure")
                        }
                    }
                }
            },
        )
        val first = requireNotNull(coordinator.startOrReplace(request(profileID = "old")))

        assertFalse(coordinator.stopExact(first))
        assertTrue(coordinator.cleanupPending)
        assertTrue(coordinator.hasRetiringReceipt(first))
        assertFalse(coordinator.hasCompletedStopReceipt(first))
        assertTrue(coordinator.stopExact(first))
        assertFalse(coordinator.cleanupPending)
        assertFalse(coordinator.resourceOwned)
        assertTrue(coordinator.hasCompletedStopReceipt(first))

        val replacement = requireNotNull(
            coordinator.startOrReplace(request(profileID = "replacement")),
        )

        assertTrue(replacement.id > first.id)
        assertTrue(coordinator.isCurrentActive(replacement))
        assertEquals(
            listOf("old:start", "old:stop", "old:stop", "replacement:start"),
            events,
        )
    }

    @Test
    fun failureClaimAndPhysicalStopHoldOperationLaneAgainstReplacement() {
        val created = AtomicInteger()
        val firstStopEntered = CountDownLatch(1)
        val releaseFirstStop = CountDownLatch(1)
        val failureRef = AtomicReference<AndroidRuntimeMonitorFailure>()
        lateinit var firstCallbacks: AndroidRuntimeMonitorCallbacks
        val coordinator = AndroidRuntimeMonitorCoordinator(
            createMonitor = { _, callbacks ->
                val index = created.incrementAndGet()
                if (index == 1) firstCallbacks = callbacks
                object : AndroidRuntimeMonitorHandle {
                    override var active = false

                    override fun start() {
                        active = true
                    }

                    override fun stop() {
                        if (index == 1) {
                            firstStopEntered.countDown()
                            assertTrue(releaseFirstStop.await(5, TimeUnit.SECONDS))
                        }
                        active = false
                    }
                }
            },
            onConnectionFailed = failureRef::set,
        )
        val firstLease = requireNotNull(coordinator.startOrReplace(request(profileID = "old")))
        firstCallbacks.onConnectionFailed("old connection failed")
        assertEquals(firstLease, failureRef.get().lease)
        val claim = AtomicReference<AndroidRuntimeMonitorFailureClaim>()
        val claimDone = CountDownLatch(1)
        Thread({
            claim.set(coordinator.claimFailureAndStop(firstLease))
            claimDone.countDown()
        }, "runtime-monitor-failure-stop-test").start()
        assertTrue(firstStopEntered.await(5, TimeUnit.SECONDS))

        val replacement = AtomicReference<AndroidRuntimeMonitorLease>()
        val replacementDone = CountDownLatch(1)
        Thread({
            replacement.set(coordinator.startOrReplace(request(profileID = "replacement")))
            replacementDone.countDown()
        }, "runtime-monitor-replacement-test").start()

        assertFalse(replacementDone.await(50, TimeUnit.MILLISECONDS))
        assertEquals(1, created.get())
        releaseFirstStop.countDown()
        assertTrue(claimDone.await(5, TimeUnit.SECONDS))
        assertTrue(replacementDone.await(5, TimeUnit.SECONDS))
        assertNull(claim.get().stopFailure)
        assertEquals(firstLease, claim.get().detached.lease)
        assertTrue(requireNotNull(replacement.get()).id > firstLease.id)
        assertEquals(2, created.get())
    }

    @Test
    fun queuedFailureIsSupersededWhenSameSessionGetsNewMonitorLease() {
        val fixture = MonitorCoordinatorFixture()
        val ref = AndroidTunnelSessionRef("a".repeat(64), 1)
        val oldLease = requireNotNull(fixture.coordinator.startOrReplace(request(sessionRef = ref)))
        fixture.created.single().emitConnectionFailed("old EOF")
        val event = fixture.failures.single()

        val newLease = requireNotNull(fixture.coordinator.startOrReplace(request(sessionRef = ref)))

        assertEquals(oldLease, event.lease)
        assertTrue(newLease.id > oldLease.id)
        assertNull(fixture.coordinator.claimFailureAndStop(event.lease))
        assertTrue(fixture.coordinator.active)
    }

    @Test
    fun failureClaimAndExactStopRaceSharesOnePhysicalCompletionReceipt() {
        val fixture = MonitorCoordinatorFixture()
        val ref = AndroidTunnelSessionRef("a".repeat(64), 1)
        val lease = requireNotNull(fixture.coordinator.startOrReplace(request(sessionRef = ref)))
        fixture.created.single().emitConnectionFailed("stream EOF")
        val ready = CountDownLatch(2)
        val start = CountDownLatch(1)
        val done = CountDownLatch(2)
        val claimed = AtomicReference<AndroidRuntimeMonitorFailureClaim?>()
        val stopped = AtomicReference<Boolean>()

        Thread({
            ready.countDown()
            try {
                if (start.await(5, TimeUnit.SECONDS)) {
                    claimed.set(fixture.coordinator.claimFailureAndStop(lease))
                }
            } finally {
                done.countDown()
            }
        }, "monitor-failure-claim-test").start()
        Thread({
            ready.countDown()
            try {
                if (start.await(5, TimeUnit.SECONDS)) {
                    stopped.set(fixture.coordinator.stopExact(lease))
                }
            } finally {
                done.countDown()
            }
        }, "monitor-exact-detach-test").start()

        assertTrue(ready.await(5, TimeUnit.SECONDS))
        start.countDown()
        assertTrue(done.await(5, TimeUnit.SECONDS))

        assertTrue(stopped.get() == true)
        claimed.get()?.let { assertEquals(lease, it.detached.lease) }
        assertFalse(fixture.coordinator.active)
        assertNull(fixture.coordinator.claimFailureAndStop(lease))
        assertTrue(fixture.coordinator.stopExact(lease))
        assertEquals(1, fixture.events.count { it == "monitor-1:stop" })
    }

    @Test
    fun monitorActivityProbeDoesNotHoldCoordinatorStateLock() {
        val activeEntered = CountDownLatch(1)
        val releaseActive = CountDownLatch(1)
        val stopEntered = CountDownLatch(1)
        val queryDone = CountDownLatch(1)
        val stopDone = CountDownLatch(1)
        val activeResult = AtomicReference<Boolean>()
        val stopResult = AtomicReference<Boolean>()
        val coordinator = AndroidRuntimeMonitorCoordinator(
            createMonitor = { _, _ ->
                object : AndroidRuntimeMonitorHandle {
                    override val active: Boolean
                        get() {
                            activeEntered.countDown()
                            assertTrue(releaseActive.await(5, TimeUnit.SECONDS))
                            return true
                        }

                    override fun start() = Unit

                    override fun awaitConnected(timeoutMs: Long): Boolean = true

                    override fun stop() {
                        stopEntered.countDown()
                    }
                }
            },
        )
        val lease = requireNotNull(coordinator.startOrReplace(request()))

        Thread({
            try {
                activeResult.set(coordinator.active)
            } finally {
                queryDone.countDown()
            }
        }, "runtime-monitor-active-probe-test").start()
        assertTrue(activeEntered.await(5, TimeUnit.SECONDS))
        Thread({
            try {
                stopResult.set(coordinator.stopExact(lease))
            } finally {
                stopDone.countDown()
            }
        }, "runtime-monitor-stop-during-active-probe-test").start()

        try {
            assertTrue(stopEntered.await(5, TimeUnit.SECONDS))
        } finally {
            releaseActive.countDown()
        }
        assertTrue(queryDone.await(5, TimeUnit.SECONDS))
        assertTrue(stopDone.await(5, TimeUnit.SECONDS))
        assertFalse(activeResult.get())
        assertTrue(stopResult.get())
    }

    @Test
    fun reentrantExactStopDoesNotInvokePhysicalStopTwice() {
        lateinit var coordinator: AndroidRuntimeMonitorCoordinator
        lateinit var lease: AndroidRuntimeMonitorLease
        var physicalStops = 0
        var nestedStopResult: Boolean? = null
        coordinator = AndroidRuntimeMonitorCoordinator(
            createMonitor = { _, _ ->
                object : AndroidRuntimeMonitorHandle {
                    override fun start() = Unit

                    override fun stop() {
                        physicalStops += 1
                        nestedStopResult = coordinator.stopExact(lease)
                    }
                }
            },
        )
        lease = requireNotNull(coordinator.startOrReplace(request()))

        assertTrue(coordinator.stopExact(lease))

        assertEquals(1, physicalStops)
        assertFalse(requireNotNull(nestedStopResult))
        assertTrue(coordinator.hasCompletedStopReceipt(lease))
    }

    private fun request(
        profileID: String = "profile-1",
        clashPort: Int = 39100,
        sessionRef: AndroidTunnelSessionRef =
            AndroidTunnelSessionRef("1".repeat(64), 1),
    ): AndroidRuntimeMonitorRequest {
        val owner = exactRuntimeTestOwner(sessionRef)
        return AndroidRuntimeMonitorRequest(
            profileID = profileID,
            clashPort = clashPort,
            sessionRef = sessionRef,
            artifactOwner = owner,
        )
    }
}

private class MonitorCoordinatorFixture(
    private val startFailure: Throwable? = null,
    private val failureDuringStart: String? = null,
    private val stopFailure: Throwable? = null,
) {
    val events = mutableListOf<String>()
    val failures = mutableListOf<AndroidRuntimeMonitorFailure>()
    val errorLogs = mutableListOf<Pair<String, Throwable>>()
    val created = mutableListOf<FakeRuntimeMonitorHandle>()

    val coordinator = AndroidRuntimeMonitorCoordinator(
        createMonitor = { request, callbacks ->
            events += "create:${request.profileID}:${request.clashPort}"
            FakeRuntimeMonitorHandle(
                name = "monitor-${created.size + 1}",
                startFailure = startFailure,
                failureDuringStart = failureDuringStart,
                stopFailure = stopFailure,
                callbacks = callbacks,
                events = events,
            ).also { created += it }
        },
        onConnectionFailed = failures::add,
        logError = { message, error -> errorLogs += message to error },
    )
}

private class FakeRuntimeMonitorHandle(
    private val name: String,
    private val startFailure: Throwable?,
    private val failureDuringStart: String?,
    private val stopFailure: Throwable?,
    private val callbacks: AndroidRuntimeMonitorCallbacks,
    private val events: MutableList<String>,
) : AndroidRuntimeMonitorHandle {
    private var monitorActive = false
    val routePlanRefreshes = mutableListOf<AndroidCoreStateVersion>()
    override val connectionOwnerEpoch get() = name

    override val active: Boolean
        get() = monitorActive

    override fun start() {
        events += "$name:start"
        startFailure?.let { throw it }
        monitorActive = true
        failureDuringStart?.let(::emitConnectionFailed)
    }

    override fun stop() {
        events += "$name:stop"
        stopFailure?.let { throw it }
        monitorActive = false
    }

    override fun requestRoutePlanSnapshotRefresh(
        expectedStateVersion: AndroidCoreStateVersion,
    ): Boolean {
        routePlanRefreshes += expectedStateVersion
        return monitorActive
    }

    override fun statusSnapshot(): AndroidRuntimeMonitorSnapshot =
        runtimeMonitorSnapshot(name.substringAfterLast('-').toLong())

    fun emitConnectionFailed(message: String) {
        monitorActive = false
        callbacks.onConnectionFailed(message)
    }

    fun becomeInactiveWithoutCallback() {
        monitorActive = false
    }
}

private fun runtimeMonitorSnapshot(eventCount: Long) = AndroidRuntimeMonitorSnapshot(
    connectionState = AndroidRuntimeMonitorConnectionState.Connected,
    eventCount = eventCount,
    observationReports = 0,
    observationsReported = 0,
    metricReports = 0,
    metricSamplesReported = 0,
    successfulMetricSamplesSkipped = 0,
    skippedEventCount = 0,
    probeQueued = 0,
    probeRun = 0,
    snapshotStages = 0,
    reportFailures = 0,
    lastError = "",
    pendingEventBatches = 0,
    droppedEventBatches = 0,
)

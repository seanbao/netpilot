package app.netpilot.android

import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.RuntimePathPlanSource
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

class RuntimeConnectionMonitorLifecycleTest {
    @Test
    fun blockedOptionalCatalogBindingCannotDelaySubscriptionAdmission() {
        val owner = exactRuntimeTestOwner(AndroidTunnelSessionRef("1".repeat(64), 1))
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val catalog = object : AndroidRuntimeRouteCatalogOwnerPort {
            override fun bind(ownerEpoch: String, artifactSHA256: String) {
                entered.countDown()
                check(release.await(5, TimeUnit.SECONDS))
            }
            override fun read(): AndroidRouteAuthoritySource? = null
            override fun clear(ownerEpoch: String) {}
        }
        val coordinator = AndroidRuntimeMonitorCoordinator(
            connectionStartTimeoutMs = 500,
            createMonitor = { request, callbacks ->
                RuntimeConnectionMonitor(
                    request.profileID, sessionRef = owner.sessionCursor.ref, artifactOwner = owner,
                    onConnectionFailed = callbacks.onConnectionFailed,
                    connectionOwner = AndroidRuntimeMonitorConnectionOwner(poisonProcess = { error(it) }),
                    commandClientFactory = RuntimeCommandClientFactory { handler ->
                        object : RuntimeCommandClientConnection {
                            override fun connect() = handler.connected()
                            override fun disconnect() {}
                        }
                    },
                    routeCatalogOwner = catalog, scopedEnhancementStatus = null,
                    runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider { testMonitorRuntimeSnapshot() },
                    logWarning = {}, logError = { _, _ -> },
                )
            },
        )
        val request = AndroidRuntimeMonitorRequest("profile-1", 39100, owner.sessionCursor.ref, owner)
        val admitted = java.util.concurrent.FutureTask { coordinator.startOrReplace(request) }
        Thread(admitted).start()
        try {
            assertTrue(entered.await(2, TimeUnit.SECONDS))
            val lease = requireNotNull(admitted.get(1, TimeUnit.SECONDS))
            assertTrue(coordinator.isCurrentActive(lease))
            val status = java.util.concurrent.FutureTask { coordinator.statusSnapshot() }
            Thread(status).start()
            assertEquals(AndroidRuntimeMonitorConnectionState.Connected, status.get(1, TimeUnit.SECONDS)?.connectionState)
        } finally {
            release.countDown()
            coordinator.stop()
        }
    }

    @Test
    fun successfulConnectPublishesConnectedUntilStop() {
        val connectionOwner = CapturingRuntimeMonitorConnectionOwner()
        val client = FakeRuntimeCommandClientConnection()
        val monitor = monitor(
            connectionOwner = connectionOwner,
            factory = RuntimeCommandClientFactory { client },
        )

        monitor.start()
        assertFalse(monitor.active)
        assertEquals(AndroidRuntimeMonitorConnectionState.Starting, monitor.statusSnapshot().connectionState)
        connectionOwner.runCaptured()

        assertFalse(monitor.active)
        assertEquals(AndroidRuntimeMonitorConnectionState.Starting, monitor.statusSnapshot().connectionState)
        monitor.connected()
        assertTrue(monitor.active)
        assertEquals(AndroidRuntimeMonitorConnectionState.Connected, monitor.statusSnapshot().connectionState)
        assertEquals(1, client.connectCalls.get())
        monitor.stop()
        assertEquals(false, monitor.active)
        assertEquals(1, client.disconnectCalls.get())
        assertEquals(AndroidRuntimeMonitorConnectionState.Stopped, monitor.statusSnapshot().connectionState)
    }

    @Test
    fun stopBeforeQueuedConnectionTaskPreventsClientCreation() {
        val connectionOwner = CapturingRuntimeMonitorConnectionOwner()
        val creates = AtomicInteger()
        val monitor = monitor(
            connectionOwner = connectionOwner,
            factory = RuntimeCommandClientFactory {
                creates.incrementAndGet()
                FakeRuntimeCommandClientConnection()
            },
        )

        monitor.start()
        monitor.stop()
        connectionOwner.runCaptured()

        assertEquals(0, creates.get())
        assertEquals(AndroidRuntimeMonitorConnectionState.Stopped, monitor.statusSnapshot().connectionState)
    }

    @Test
    fun stopWhileFactoryIsCreatingRejectsAndClosesLateClient() {
        val factoryEntered = CountDownLatch(1)
        val releaseFactory = CountDownLatch(1)
        val client = FakeRuntimeCommandClientConnection()
        val connectionOwner = concreteConnectionOwner()
        val monitor = monitor(
            connectionOwner = connectionOwner,
            factory = RuntimeCommandClientFactory {
                factoryEntered.countDown()
                assertTrue(releaseFactory.await(5, TimeUnit.SECONDS))
                client
            },
        )

        monitor.start()
        assertTrue(factoryEntered.await(5, TimeUnit.SECONDS))
        val stopCompleted = stopInBackground(monitor)
        assertFalse(stopCompleted.await(50, TimeUnit.MILLISECONDS))
        awaitStoppedState(monitor)
        releaseFactory.countDown()

        assertTrue(stopCompleted.await(5, TimeUnit.SECONDS))
        assertTrue(client.disconnected.await(5, TimeUnit.SECONDS))
        assertEquals(0, client.connectCalls.get())
        assertEquals(1, client.disconnectCalls.get())
        assertEquals(AndroidRuntimeMonitorConnectionState.Stopped, monitor.statusSnapshot().connectionState)
    }

    @Test
    fun stopDuringConnectDisconnectsBeforeAndAfterLateConnectionCompletes() {
        val connectEntered = CountDownLatch(1)
        val releaseConnect = CountDownLatch(1)
        val disconnectedTwice = CountDownLatch(2)
        val client = FakeRuntimeCommandClientConnection(
            onConnect = {
                connectEntered.countDown()
                assertTrue(releaseConnect.await(5, TimeUnit.SECONDS))
            },
            onDisconnect = { disconnectedTwice.countDown() },
        )
        val connectionOwner = concreteConnectionOwner()
        val monitor = monitor(
            connectionOwner = connectionOwner,
            factory = RuntimeCommandClientFactory { client },
        )

        monitor.start()
        assertTrue(connectEntered.await(5, TimeUnit.SECONDS))
        val stopCompleted = stopInBackground(monitor)
        assertFalse(stopCompleted.await(50, TimeUnit.MILLISECONDS))
        assertTrue(client.disconnected.await(5, TimeUnit.SECONDS))
        releaseConnect.countDown()

        assertTrue(stopCompleted.await(5, TimeUnit.SECONDS))
        assertTrue(disconnectedTwice.await(5, TimeUnit.SECONDS))
        assertEquals(1, client.connectCalls.get())
        assertEquals(2, client.disconnectCalls.get())
        assertEquals(AndroidRuntimeMonitorConnectionState.Stopped, monitor.statusSnapshot().connectionState)
    }

    @Test
    fun stopTimeoutPoisonsOwnerAndLateConnectCannotRestoreMonitor() {
        val poison = mutableListOf<String>()
        val connectionOwner = AndroidRuntimeMonitorConnectionOwner(poisonProcess = poison::add)
        val connectEntered = CountDownLatch(1)
        val releaseConnect = CountDownLatch(1)
        val client = FakeRuntimeCommandClientConnection(
            onConnect = {
                connectEntered.countDown()
                assertTrue(releaseConnect.await(5, TimeUnit.SECONDS))
            },
        )
        val monitor = monitor(
            connectionOwner = connectionOwner,
            factory = RuntimeCommandClientFactory { client },
            connectionStopTimeoutMs = 20L,
        )
        monitor.start()
        assertTrue(connectEntered.await(5, TimeUnit.SECONDS))

        val failure = runCatching { monitor.stop() }.exceptionOrNull()

        assertTrue(failure is IllegalStateException)
        assertTrue(failure?.message.orEmpty().contains("did not exit within 20ms"))
        assertEquals(1, poison.size)
        assertTrue(connectionOwner.snapshot().processPoisoned)
        assertEquals(AndroidRuntimeMonitorConnectionState.Stopped, monitor.statusSnapshot().connectionState)

        releaseConnect.countDown()
        monitor.stop()
        assertEquals(2, client.disconnectCalls.get())
        assertEquals(false, monitor.active)
        assertTrue(connectionOwner.snapshot().processPoisoned)
    }

    @Test
    fun launcherFailureIsSynchronousAndFailsClosed() {
        val monitor = monitor(
            connectionOwner = RejectingRuntimeMonitorConnectionOwner,
            factory = RuntimeCommandClientFactory {
                fail("client must not be created when launch fails")
                FakeRuntimeCommandClientConnection()
            },
        )

        val failure = runCatching { monitor.start() }.exceptionOrNull()

        assertTrue(failure is IllegalStateException)
        assertEquals("injected connection owner rejection", failure?.message)
        assertEquals(AndroidRuntimeMonitorConnectionState.Failed, monitor.statusSnapshot().connectionState)
        assertEquals(false, monitor.active)
        monitor.stop()
    }

    @Test
    fun asynchronousInitialConnectFailureNotifiesOwnerExactlyOnce() {
        val connectionOwner = CapturingRuntimeMonitorConnectionOwner()
        val failures = mutableListOf<String>()
        val client = FakeRuntimeCommandClientConnection(
            onConnect = { error("dial failed") },
        )
        val monitor = monitor(
            connectionOwner = connectionOwner,
            factory = RuntimeCommandClientFactory { client },
            onConnectionFailed = failures::add,
        )

        monitor.start()
        connectionOwner.runCaptured()
        monitor.disconnected("late duplicate")

        assertEquals(false, monitor.active)
        assertEquals(AndroidRuntimeMonitorConnectionState.Failed, monitor.statusSnapshot().connectionState)
        assertEquals("dial failed", monitor.statusSnapshot().lastError)
        assertEquals(1L, monitor.statusSnapshot().reportFailures)
        assertEquals(listOf("dial failed"), failures)
        assertEquals(1, client.connectCalls.get())
        assertEquals(1, client.disconnectCalls.get())
    }

    @Test
    fun intentionalStopSuppressesItsLateDisconnectedCallback() {
        val connectionOwner = CapturingRuntimeMonitorConnectionOwner()
        val failures = mutableListOf<String>()
        val monitor = monitor(
            connectionOwner = connectionOwner,
            factory = RuntimeCommandClientFactory { FakeRuntimeCommandClientConnection() },
            onConnectionFailed = failures::add,
        )
        monitor.start()
        connectionOwner.runCaptured()
        monitor.connected()

        monitor.stop()
        monitor.disconnected("expected EOF from disconnect")

        assertEquals(false, monitor.active)
        assertEquals(AndroidRuntimeMonitorConnectionState.Stopped, monitor.statusSnapshot().connectionState)
        assertEquals(0L, monitor.statusSnapshot().reportFailures)
        assertEquals(emptyList<String>(), failures)
    }

    @Test
    fun monitorIsExplicitlySingleUse() {
        val connectionOwner = CapturingRuntimeMonitorConnectionOwner()
        val monitor = monitor(
            connectionOwner = connectionOwner,
            factory = RuntimeCommandClientFactory { FakeRuntimeCommandClientConnection() },
        )

        monitor.start()
        val failure = runCatching { monitor.start() }.exceptionOrNull()

        assertTrue(failure is IllegalStateException)
        assertEquals("runtime connection monitor can only be started once", failure?.message)
        monitor.stop()
        connectionOwner.runCaptured()
    }

    @Test
    fun disconnectedCallbackPublishesFailedAndInactiveThenOwnerIsNotifiedOnce() {
        val connectionOwner = CapturingRuntimeMonitorConnectionOwner()
        val failures = mutableListOf<String>()
        val client = FakeRuntimeCommandClientConnection()
        val monitor = monitor(
            connectionOwner = connectionOwner,
            factory = RuntimeCommandClientFactory { client },
            onConnectionFailed = failures::add,
        )
        monitor.start()
        connectionOwner.runCaptured()
        monitor.connected()

        monitor.disconnected("control socket lost")
        monitor.disconnected("duplicate")

        assertEquals(false, monitor.active)
        assertEquals(AndroidRuntimeMonitorConnectionState.Failed, monitor.statusSnapshot().connectionState)
        assertEquals("control socket lost", monitor.statusSnapshot().lastError)
        assertEquals(listOf("control socket lost"), failures)
        assertEquals(1, client.disconnectCalls.get())
        monitor.stop()
        assertEquals(1, client.disconnectCalls.get())
        assertEquals(AndroidRuntimeMonitorConnectionState.Stopped, monitor.statusSnapshot().connectionState)
    }

    @Test
    fun lateConnectedCallbackAfterStopCannotRestoreResourceProof() {
        val connectionOwner = CapturingRuntimeMonitorConnectionOwner()
        val monitor = monitor(
            connectionOwner = connectionOwner,
            factory = RuntimeCommandClientFactory { FakeRuntimeCommandClientConnection() },
        )
        monitor.start()

        monitor.stop()
        monitor.connected()

        assertFalse(monitor.active)
        assertFalse(monitor.awaitConnected(1L))
        assertEquals(AndroidRuntimeMonitorConnectionState.Stopped, monitor.statusSnapshot().connectionState)
    }

    @Test
    fun disconnectThenConnectThrowNotifiesOnceAndCannotReturnToConnected() {
        val connectionOwner = CapturingRuntimeMonitorConnectionOwner()
        val failures = mutableListOf<String>()
        lateinit var monitor: RuntimeConnectionMonitor
        val client = FakeRuntimeCommandClientConnection(
            onConnect = {
                monitor.disconnected("lost while connecting")
                error("late connect failure")
            },
        )
        monitor = monitor(
            connectionOwner = connectionOwner,
            factory = RuntimeCommandClientFactory { client },
            onConnectionFailed = failures::add,
        )

        monitor.start()
        connectionOwner.runCaptured()

        assertEquals(false, monitor.active)
        assertEquals(AndroidRuntimeMonitorConnectionState.Failed, monitor.statusSnapshot().connectionState)
        // The disconnect callback closes the owned client immediately. The late return from
        // connect closes it again defensively in case native connect revived resources.
        assertEquals(2, client.disconnectCalls.get())
        assertEquals(listOf("lost while connecting"), failures)
    }

    private fun monitor(
        connectionOwner: AndroidRuntimeMonitorConnectionOwnerPort,
        factory: RuntimeCommandClientFactory,
        onConnectionFailed: (String) -> Unit = {},
        connectionStopTimeoutMs: Long = 5_000L,
    ): RuntimeConnectionMonitor {
        return RuntimeConnectionMonitor(
            profileID = "profile-1",
            onConnectionFailed = onConnectionFailed,
            commandClientFactory = factory,
            connectionOwner = connectionOwner,
            connectionStopTimeoutMs = connectionStopTimeoutMs,
            runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider { testMonitorRuntimeSnapshot() },
            runtimePathPlanner = AndroidRuntimePathPlanningPort(::testMonitorRuntimePlan),
            runtimeEvidencePort = object : AndroidRuntimeEvidencePort {
                override fun reportMetricSamples(
                    profileID: String,
                    samples: List<MetricSample>,
                ): AndroidMetricSampleReportReceipt = error("not used")

                override fun reportRuntimeObservations(
                    profileID: String,
                    observations: List<RuntimeObservation>,
                ): AndroidRuntimeObservationReportReceipt = error("not used")
            },
            logWarning = {},
            logError = { _, _ -> },
        )
    }
}

private fun testMonitorRuntimePlan(data: AndroidRuntimeSnapshot?, host: String): RuntimePathPlanDecision =
    RuntimePathPlanDecision(
        selection = RuntimePathSelection(
            emptyList(),
            RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS,
        ),
        matchKey = RuntimeMatchKey("DOMAIN", host),
        probePolicy = RuntimeProbePolicy(
            enabled = true,
            logLevel = "error",
            suspectThreshold = 2,
            probeTimeoutMS = 5000,
            probeExpected = "auto",
        ),
    )

private fun testMonitorRuntimeSnapshot(): AndroidRuntimeSnapshot = AndroidRuntimeSnapshot(
    profileID = "profile-1",
    stateVersion = testCoreStateVersion(1),
    policy = AndroidRuntimePolicySnapshot(
        enabled = true,
        candidatePaths = emptyList(),
        strategy = "balanced",
        logLevel = "error",
        cacheTTLSeconds = 0,
        suspectThreshold = 2,
        probeTimeoutMS = 5_000,
        probeExpected = "auto",
        bandwidthBytes = 0,
    ),
    availablePaths = emptyList(),
    rules = emptyList(),
    decisionCaches = emptyList(),
)

private class CapturingRuntimeMonitorConnectionOwner :
    AndroidRuntimeMonitorConnectionOwnerPort {
    private var task: (() -> Unit)? = null
    private var nextGeneration = 0L
    private var ticket: AndroidRuntimeMonitorConnectionTicket? = null

    override fun launch(
        acceptTicket: (AndroidRuntimeMonitorConnectionTicket) -> Boolean,
        task: () -> Unit,
    ): AndroidRuntimeMonitorConnectionAdmission {
        check(this.task == null)
        nextGeneration += 1
        val admitted = AndroidRuntimeMonitorConnectionTicket(nextGeneration)
        check(acceptTicket(admitted))
        ticket = admitted
        this.task = task
        return AndroidRuntimeMonitorConnectionAdmission.Admitted(admitted)
    }

    override fun stop(
        ticket: AndroidRuntimeMonitorConnectionTicket,
        timeoutMs: Long,
    ): AndroidRuntimeMonitorConnectionStopResult {
        check(timeoutMs > 0)
        return if (this.ticket == ticket) {
            this.ticket = null
            AndroidRuntimeMonitorConnectionStopResult(
                AndroidRuntimeMonitorConnectionStopKind.Stopped,
                "captured task stopped",
            )
        } else {
            AndroidRuntimeMonitorConnectionStopResult(
                AndroidRuntimeMonitorConnectionStopKind.Stale,
                "captured task ticket is stale",
            )
        }
    }

    override fun snapshot() = AndroidRuntimeMonitorConnectionOwnerSnapshot(
        activeGeneration = ticket?.generation,
        taskCompleted = false,
        processPoisoned = false,
        poisonDetail = null,
    )

    fun runCaptured() {
        requireNotNull(task).invoke()
    }
}

private object RejectingRuntimeMonitorConnectionOwner :
    AndroidRuntimeMonitorConnectionOwnerPort {
    override fun launch(
        acceptTicket: (AndroidRuntimeMonitorConnectionTicket) -> Boolean,
        task: () -> Unit,
    ) = AndroidRuntimeMonitorConnectionAdmission.Rejected(
        detail = "injected connection owner rejection",
        processPoisoned = false,
    )

    override fun stop(
        ticket: AndroidRuntimeMonitorConnectionTicket,
        timeoutMs: Long,
    ) = error("rejected owner cannot be stopped")

    override fun snapshot() = AndroidRuntimeMonitorConnectionOwnerSnapshot(
        activeGeneration = null,
        taskCompleted = false,
        processPoisoned = false,
        poisonDetail = null,
    )
}

private class FakeRuntimeCommandClientConnection(
    private val onConnect: () -> Unit = {},
    private val onDisconnect: () -> Unit = {},
) : RuntimeCommandClientConnection {
    val connectCalls = AtomicInteger()
    val disconnectCalls = AtomicInteger()
    val disconnected = CountDownLatch(1)

    override fun connect() {
        connectCalls.incrementAndGet()
        onConnect()
    }

    override fun disconnect() {
        disconnectCalls.incrementAndGet()
        onDisconnect()
        disconnected.countDown()
    }
}

private fun concreteConnectionOwner() = AndroidRuntimeMonitorConnectionOwner(poisonProcess = {})

private fun stopInBackground(monitor: RuntimeConnectionMonitor): CountDownLatch {
    val completed = CountDownLatch(1)
    Thread({
        try {
            monitor.stop()
        } finally {
            completed.countDown()
        }
    }, "runtime-monitor-stop-test").start()
    return completed
}

private fun awaitStoppedState(monitor: RuntimeConnectionMonitor) {
    val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
    while (
        monitor.statusSnapshot().connectionState != AndroidRuntimeMonitorConnectionState.Stopped &&
        System.nanoTime() < deadline
    ) {
        Thread.yield()
    }
    assertEquals(AndroidRuntimeMonitorConnectionState.Stopped, monitor.statusSnapshot().connectionState)
}

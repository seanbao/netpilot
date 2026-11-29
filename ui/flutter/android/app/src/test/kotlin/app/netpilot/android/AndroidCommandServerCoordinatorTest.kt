package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidCommandServerCoordinatorTest {
    @Test
    fun `start initializes runtime and network before starting Mihomo`() {
        val events = mutableListOf<String>()
        val handle = RecordingEngineHandle(events)
        val coordinator = coordinator(events) { handle }

        assertSame(handle, coordinator.start("config-a"))

        assertEquals(
            listOf("setup", "network-start", "create", "engine-start:config-a"),
            events,
        )
        assertTrue(coordinator.active)
        assertSame(handle, coordinator.currentHandle())
    }

    @Test
    fun `reload stays on the same Mihomo and TUN generation`() {
        val events = mutableListOf<String>()
        val handle = RecordingEngineHandle(events)
        val coordinator = coordinator(events) { handle }
        coordinator.start("config-a")

        coordinator.reload("config-b")

        assertEquals(1, events.count { it == "network-start" })
        assertEquals(1, events.count { it == "create" })
        assertEquals(1, handle.starts)
        assertEquals(listOf("config-b"), handle.reloads)
    }

    @Test
    fun `replacement retires old engine before starting new generation`() {
        val events = mutableListOf<String>()
        val first = RecordingEngineHandle(events, "first")
        val second = RecordingEngineHandle(events, "second")
        val handles = ArrayDeque(listOf(first, second))
        val coordinator = coordinator(events) { handles.removeFirst() }
        coordinator.start("config-a")

        coordinator.start("config-b")

        assertEquals(
            listOf(
                "setup",
                "network-start",
                "create",
                "first-start:config-a",
                "first-stop",
                "first-close",
                "network-stop",
                "setup",
                "network-start",
                "create",
                "second-start:config-b",
            ),
            events,
        )
        assertSame(second, coordinator.currentHandle())
    }

    @Test
    fun `failed native start retires engine and network ownership`() {
        val events = mutableListOf<String>()
        val failure = IllegalStateException("native start failed")
        val handle = RecordingEngineHandle(events, startFailure = failure)
        val coordinator = coordinator(events) { handle }

        assertSame(failure, assertThrows(IllegalStateException::class.java) {
            coordinator.start("bad-config")
        })

        assertFalse(coordinator.active)
        assertEquals(1, handle.stops)
        assertEquals(1, handle.closes)
        assertEquals(1, events.count { it == "network-stop" })
    }

    @Test
    fun `stale exact stop closes only stale handle and preserves newer lease`() {
        val events = mutableListOf<String>()
        val current = RecordingEngineHandle(events, "current")
        val stale = RecordingEngineHandle(events, "stale")
        val coordinator = coordinator(events) { current }
        coordinator.start("config")
        events.clear()

        assertFalse(coordinator.stopIfCurrent(stale))

        assertTrue(coordinator.active)
        assertSame(current, coordinator.currentHandle())
        assertEquals(listOf("stale-stop", "stale-close"), events)
    }

    @Test
    fun `current stop closes the engine before reporting a network failure`() {
        val events = mutableListOf<String>()
        val failures = mutableListOf<Pair<String, Throwable>>()
        val networkFailure = IllegalStateException("network stop failed")
        val handle = RecordingEngineHandle(events)
        val coordinator = AndroidCommandServerCoordinator(
            setupRuntime = { events += "setup" },
            startNetworkMonitor = { events += "network-start" },
            stopNetworkMonitor = {
                events += "network-stop"
                throw networkFailure
            },
            createServer = {
                events += "create"
                handle
            },
            logError = { message, failure -> failures += message to failure },
        )
        coordinator.start("config")
        events.clear()

        assertFalse(coordinator.stopIfCurrent(handle))

        assertFalse(coordinator.active)
        assertTrue(coordinator.cleanupPending)
        assertEquals(1, handle.stops)
        assertEquals(1, handle.closes)
        assertEquals(listOf("engine-stop", "engine-close", "network-stop"), events)
        assertEquals(1, failures.size)
        assertTrue(failures.single().first.startsWith("network monitor stop failed:"))
        assertSame(networkFailure, failures.single().second)
    }

    @Test
    fun `current stop keeps the physical route until engine shutdown completes`() {
        val events = CopyOnWriteArrayList<String>()
        val enteredClose = CountDownLatch(1)
        val releaseClose = CountDownLatch(1)
        val stopCompleted = CountDownLatch(1)
        val handle = RecordingEngineHandle(
            events = events,
            onClose = {
                enteredClose.countDown()
                assertTrue(releaseClose.await(5, TimeUnit.SECONDS))
            },
        )
        val coordinator = coordinator(events) { handle }
        coordinator.start("config")
        events.clear()

        val stopped = AtomicReference<Boolean>()
        val stopThread = Thread {
            stopped.set(coordinator.stopIfCurrent(handle))
            stopCompleted.countDown()
        }
        stopThread.start()

        assertTrue(enteredClose.await(5, TimeUnit.SECONDS))
        assertFalse(
            "physical route was revoked while Mihomo shutdown could still create sockets",
            events.contains("network-stop"),
        )
        assertFalse(stopCompleted.await(100, TimeUnit.MILLISECONDS))

        releaseClose.countDown()
        stopThread.join(5_000L)

        assertFalse(stopThread.isAlive)
        assertTrue(stopped.get())
        assertEquals(
            listOf("engine-stop", "engine-close", "network-stop"),
            events,
        )
    }

    @Test
    fun `engine shutdown failure still revokes the route and blocks a successor`() {
        val events = mutableListOf<String>()
        val failures = mutableListOf<Pair<String, Throwable>>()
        val closeFailure = IllegalStateException("native shutdown failed")
        val first = RecordingEngineHandle(
            events = events,
            name = "first",
            closeFailure = closeFailure,
        )
        val second = RecordingEngineHandle(events, "second")
        val handles = ArrayDeque(listOf(first, second))
        val coordinator = AndroidCommandServerCoordinator(
            setupRuntime = { events += "setup" },
            startNetworkMonitor = { events += "network-start" },
            stopNetworkMonitor = { events += "network-stop" },
            createServer = {
                events += "create"
                handles.removeFirst()
            },
            logError = { message, failure -> failures += message to failure },
        )
        coordinator.start("config-a")
        events.clear()

        assertFalse(coordinator.stopIfCurrent(first))

        assertEquals(
            listOf("first-stop", "first-close", "network-stop"),
            events,
        )
        assertTrue(coordinator.cleanupPending)
        assertEquals(1, failures.size)
        assertEquals("Mihomo runtime shutdown failed", failures.single().first)
        assertSame(closeFailure, failures.single().second)

        events.clear()
        val successorFailure = assertThrows(IllegalStateException::class.java) {
            coordinator.start("config-b")
        }
        assertTrue(successorFailure.message.orEmpty().contains("cleanup remains pending"))
        assertTrue(events.isEmpty())
        assertTrue(coordinator.cleanupPending)
        assertFalse(coordinator.active)
        assertEquals(1, first.stops)
        assertEquals(0, second.starts)
    }

    @Test
    fun `same exact handle retries only failed network cleanup and releases receipt`() {
        val events = mutableListOf<String>()
        var networkStopAttempts = 0
        val handle = RecordingEngineHandle(events)
        val coordinator = AndroidCommandServerCoordinator(
            setupRuntime = { events += "setup" },
            startNetworkMonitor = { events += "network-start" },
            stopNetworkMonitor = {
                events += "network-stop"
                networkStopAttempts += 1
                if (networkStopAttempts == 1) error("transient route clear failure")
            },
            createServer = {
                events += "create"
                handle
            },
        )
        coordinator.start("config")
        events.clear()

        assertFalse(coordinator.stopIfCurrent(handle))
        assertTrue(coordinator.cleanupPending)
        assertEquals(listOf("engine-stop", "engine-close", "network-stop"), events)

        events.clear()
        assertTrue(coordinator.stopIfCurrent(handle))
        assertFalse(coordinator.cleanupPending)
        assertEquals(listOf("network-stop"), events)
        assertEquals(1, handle.stops)
        assertEquals(1, handle.closes)
    }

    @Test
    fun `next start drains exact pending cleanup before creating a replacement`() {
        val events = mutableListOf<String>()
        var networkStopAttempts = 0
        val first = RecordingEngineHandle(events, "first")
        val second = RecordingEngineHandle(events, "second")
        val handles = ArrayDeque(listOf(first, second))
        val coordinator = AndroidCommandServerCoordinator(
            setupRuntime = { events += "setup" },
            startNetworkMonitor = { events += "network-start" },
            stopNetworkMonitor = {
                events += "network-stop"
                networkStopAttempts += 1
                if (networkStopAttempts == 1) error("transient route clear failure")
            },
            createServer = {
                events += "create"
                handles.removeFirst()
            },
        )
        coordinator.start("config-a")
        assertFalse(coordinator.stopIfCurrent(first))
        events.clear()

        assertSame(second, coordinator.start("config-b"))

        assertEquals(
            listOf(
                "network-stop",
                "setup",
                "network-start",
                "create",
                "second-start:config-b",
            ),
            events,
        )
        assertFalse(coordinator.cleanupPending)
        assertSame(second, coordinator.currentHandle())
    }

    @Test
    fun `replacement is rejected while exact prior cleanup still fails`() {
        val events = mutableListOf<String>()
        val first = RecordingEngineHandle(events, "first")
        val coordinator = AndroidCommandServerCoordinator(
            setupRuntime = { events += "setup" },
            startNetworkMonitor = { events += "network-start" },
            stopNetworkMonitor = {
                events += "network-stop"
                error("persistent route clear failure")
            },
            createServer = {
                events += "create"
                first
            },
        )
        coordinator.start("config-a")
        assertFalse(coordinator.stopIfCurrent(first))
        events.clear()

        val failure = assertThrows(IllegalStateException::class.java) {
            coordinator.start("config-b")
        }

        assertTrue(failure.message.orEmpty().contains("cleanup remains pending"))
        assertEquals(listOf("network-stop"), events)
        assertTrue(coordinator.cleanupPending)
        assertFalse(coordinator.active)
    }

    @Test
    fun `invalidating an in-flight start prevents stale publication`() {
        val events = mutableListOf<String>()
        val enteredStart = CountDownLatch(1)
        val releaseStart = CountDownLatch(1)
        val handle = RecordingEngineHandle(
            events = events,
            onStart = {
                enteredStart.countDown()
                assertTrue(releaseStart.await(5, TimeUnit.SECONDS))
            },
        )
        val coordinator = coordinator(events) { handle }
        var failure: Throwable? = null
        val thread = Thread {
            runCatching { coordinator.start("config") }.onFailure { failure = it }
        }
        thread.start()
        assertTrue(enteredStart.await(5, TimeUnit.SECONDS))

        val retirement = coordinator.invalidate()
        coordinator.executeStop(retirement)
        releaseStart.countDown()
        thread.join(5_000L)

        assertFalse(thread.isAlive)
        assertFalse(coordinator.active)
        assertTrue(handle.closes >= 1)
        assertTrue(
            failure is IllegalStateException &&
                failure?.message.orEmpty().contains("lease was invalidated"),
        )
    }

    @Test
    fun `in flight production handle start and exact stop serialize native shutdown once`() {
        val events = CopyOnWriteArrayList<String>()
        val enteredStartTun = CountDownLatch(1)
        val releaseStartTun = CountDownLatch(1)
        val stopCompleted = CountDownLatch(1)
        val owner = Any()
        val handle = AndroidMihomoEngineRuntimeHandle(
            platformOwner = owner,
            attachPlatform = { events += "attach" },
            detachPlatform = { events += "detach" },
            withBootstrapPlatform = { _, _, prepare -> prepare() },
            beginPreparation = { AndroidMihomoConfigPreparation({ events += "prepare" }, { events += "load" }, {}) },
            reloadConfig = {},
            openTun = { events += "open-tun"; 42 },
            startTun = {
                events += "start-tun"
                enteredStartTun.countDown()
                assertTrue(releaseStartTun.await(5, TimeUnit.SECONDS))
            },
            releaseTunAfterFailedStart = { events += "release-failed-tun" },
            stopTun = { events += "stop-tun" },
            shutdown = { events += "shutdown" },
        )
        val coordinator = AndroidCommandServerCoordinator(
            setupRuntime = {},
            startNetworkMonitor = {},
            stopNetworkMonitor = { events += "network-stop" },
            createServer = { handle },
        )
        val startFailure = AtomicReference<Throwable?>()
        val startThread = Thread {
            runCatching { coordinator.start("yaml") }
                .onFailure(startFailure::set)
        }
        val stopResult = AtomicReference<Boolean>()
        startThread.start()
        assertTrue(enteredStartTun.await(5, TimeUnit.SECONDS))

        val stopThread = Thread {
            stopResult.set(coordinator.stopIfCurrent(handle))
            stopCompleted.countDown()
        }
        stopThread.start()
        assertFalse(stopCompleted.await(100, TimeUnit.MILLISECONDS))

        releaseStartTun.countDown()
        startThread.join(5_000L)
        stopThread.join(5_000L)

        assertFalse(startThread.isAlive)
        assertFalse(stopThread.isAlive)
        assertTrue(stopResult.get())
        assertTrue(startFailure.get()?.message.orEmpty().contains("lease was invalidated"))
        assertEquals(1, events.count { it == "stop-tun" })
        assertEquals(1, events.count { it == "shutdown" })
        assertEquals(1, events.count { it == "detach" })
        assertEquals(0, events.count { it == "release-failed-tun" })
    }

    private fun coordinator(
        events: MutableList<String>,
        create: () -> AndroidEngineRuntimeHandle,
    ) = AndroidCommandServerCoordinator(
        setupRuntime = { events += "setup" },
        startNetworkMonitor = { events += "network-start" },
        stopNetworkMonitor = { events += "network-stop" },
        createServer = {
            events += "create"
            create()
        },
    )
}

class AndroidMihomoEngineRuntimeHandleTest {
    @Test
    fun `native Start reports the exact last entered bounded stage`() {
        val stages = mutableListOf<AndroidMihomoNativeStartStage>()
        val runtime = AndroidMihomoEngineRuntimeHandle(
            platformOwner = Any(),
            attachPlatform = {},
            detachPlatform = {},
            withBootstrapPlatform = { _, _, prepare -> prepare() },
            beginPreparation = { AndroidMihomoConfigPreparation({}, {}, {}) },
            reloadConfig = {},
            openTun = { 42 },
            startTun = {},
            releaseTunAfterFailedStart = {},
            reportStartStage = stages::add,
        )

        runtime.start("yaml")

        assertEquals(
            listOf(
                AndroidMihomoNativeStartStage.WaitingForUnderlay,
                AndroidMihomoNativeStartStage.ValidatingConfig,
                AndroidMihomoNativeStartStage.EstablishingTun,
                AndroidMihomoNativeStartStage.ApplyingConfig,
                AndroidMihomoNativeStartStage.StartingTun,
                AndroidMihomoNativeStartStage.Completed,
            ),
            stages,
        )
    }

    @Test
    fun `native start establishes exact Android route before applying Mihomo config`() {
        val events = mutableListOf<String>()
        val owner = Any()
        val runtime = runtime(owner, events)

        runtime.start("yaml")

        assertEquals(
            listOf("dns:192.0.2.53", "prepare:yaml", "dns:", "open-tun", "attach", "load:yaml", "start-tun:42"),
            events,
        )
    }

    @Test
    fun `reload lets Mihomo validate once without rebuilding TUN`() {
        val events = mutableListOf<String>()
        val runtime = runtime(Any(), events)
        runtime.start("first")
        events.clear()

        runtime.reload("second")

        assertEquals(listOf("reload:second"), events)
    }

    @Test
    fun `legacy JSON artifact is rejected before load TUN or running state`() {
        val events = mutableListOf<String>()
        val stages = mutableListOf<AndroidMihomoNativeStartStage>()
        val runtime = runtime(
            owner = Any(),
            events = events,
            prepare = { config ->
                events += "prepare:$config"
                throw IllegalArgumentException("Mihomo requires YAML")
            },
            reportStartStage = stages::add,
        )

        assertThrows(IllegalArgumentException::class.java) {
            runtime.start("{\"inbounds\":[]}")
        }

        assertEquals(
            listOf("dns:192.0.2.53", "prepare:{\"inbounds\":[]}", "dns:"),
            events,
        )
        assertEquals(
            listOf(
                AndroidMihomoNativeStartStage.WaitingForUnderlay,
                AndroidMihomoNativeStartStage.ValidatingConfig,
                AndroidMihomoNativeStartStage.Failed,
            ),
            stages,
        )
        assertFalse(events.any { it == "open-tun" || it.startsWith("load:") || it.startsWith("start-tun:") })
    }

    @Test
    fun `failed Mihomo TUN adoption synchronously releases the established Android TUN`() {
        val events = mutableListOf<String>()
        val failure = IllegalStateException("Mihomo rejected TUN")
        val runtime = runtime(
            owner = Any(),
            events = events,
            startTun = {
                events += "start-tun:$it"
                throw failure
            },
        )

        assertSame(
            failure,
            assertThrows(IllegalStateException::class.java) {
                runtime.start("yaml")
            },
        )

        assertEquals(
            listOf(
                "dns:192.0.2.53", "prepare:yaml", "dns:",
                "open-tun",
                "attach",
                "load:yaml",
                "start-tun:42",
                "stop-tun",
                "shutdown",
                "release-failed-tun",
                "detach",
            ),
            events,
        )
    }

    @Test
    fun `coordinator does not repeat cleanup owned by a failed production handle start`() {
        val events = mutableListOf<String>()
        val owner = Any()
        val runtime = runtime(
            owner = owner,
            events = events,
            startTun = {
                events += "start-tun:$it"
                error("Mihomo rejected TUN")
            },
        )
        val coordinator = AndroidCommandServerCoordinator(
            setupRuntime = {},
            startNetworkMonitor = { events += "network-start" },
            stopNetworkMonitor = { events += "network-stop" },
            createServer = { runtime },
        )

        assertThrows(IllegalStateException::class.java) {
            coordinator.start("yaml")
        }

        assertEquals(1, events.count { it == "stop-tun" })
        assertEquals(1, events.count { it == "shutdown" })
        assertEquals(1, events.count { it == "release-failed-tun" })
        assertEquals(1, events.count { it == "detach" })
        assertFalse(coordinator.active)
        assertFalse(coordinator.cleanupPending)
    }

    @Test
    fun `production stopTun failure still attempts shutdown detach and route cleanup and blocks successor`() {
        val events = mutableListOf<String>()
        val failure = IllegalStateException("stopTun failed")
        val failures = mutableListOf<Pair<String, Throwable>>()
        val runtime = runtime(
            owner = Any(),
            events = events,
            stopTun = {
                events += "stop-tun"
                throw failure
            },
        )
        val successor = RecordingEngineHandle(events, "successor")
        var createAttempts = 0
        val coordinator = AndroidCommandServerCoordinator(
            setupRuntime = { events += "setup" },
            startNetworkMonitor = { events += "network-start" },
            stopNetworkMonitor = { events += "network-stop" },
            createServer = {
                createAttempts += 1
                if (createAttempts == 1) runtime else successor
            },
            logError = { message, error -> failures += message to error },
        )
        coordinator.start("yaml")
        events.clear()

        assertFalse(coordinator.stopIfCurrent(runtime))

        assertEquals(
            listOf("stop-tun", "shutdown", "detach", "network-stop"),
            events,
        )
        assertFalse(coordinator.active)
        assertTrue(coordinator.cleanupPending)
        assertEquals(1, failures.size)
        assertEquals("Mihomo runtime shutdown failed", failures.single().first)
        assertSame(failure, failures.single().second)

        events.clear()
        val successorFailure = assertThrows(IllegalStateException::class.java) {
            coordinator.start("next-yaml")
        }
        assertTrue(successorFailure.message.orEmpty().contains("cleanup remains pending"))
        assertTrue(events.isEmpty())
        assertEquals(1, createAttempts)
        assertEquals(0, successor.starts)
        assertTrue(coordinator.cleanupPending)
    }

    @Test
    fun `production shutdown failure still attempts detach and route cleanup and blocks successor`() {
        val events = mutableListOf<String>()
        val failure = IllegalStateException("shutdown failed")
        val failures = mutableListOf<Pair<String, Throwable>>()
        val runtime = runtime(
            owner = Any(),
            events = events,
            shutdown = {
                events += "shutdown"
                throw failure
            },
        )
        val successor = RecordingEngineHandle(events, "successor")
        var createAttempts = 0
        val coordinator = AndroidCommandServerCoordinator(
            setupRuntime = { events += "setup" },
            startNetworkMonitor = { events += "network-start" },
            stopNetworkMonitor = { events += "network-stop" },
            createServer = {
                createAttempts += 1
                if (createAttempts == 1) runtime else successor
            },
            logError = { message, error -> failures += message to error },
        )
        coordinator.start("yaml")
        events.clear()

        assertFalse(coordinator.stopIfCurrent(runtime))

        assertEquals(
            listOf("stop-tun", "shutdown", "detach", "network-stop"),
            events,
        )
        assertFalse(coordinator.active)
        assertTrue(coordinator.cleanupPending)
        assertEquals(1, failures.size)
        assertEquals("Mihomo runtime shutdown failed", failures.single().first)
        assertSame(failure, failures.single().second)

        events.clear()
        val successorFailure = assertThrows(IllegalStateException::class.java) {
            coordinator.start("next-yaml")
        }
        assertTrue(successorFailure.message.orEmpty().contains("cleanup remains pending"))
        assertTrue(events.isEmpty())
        assertEquals(1, createAttempts)
        assertEquals(0, successor.starts)
        assertTrue(coordinator.cleanupPending)
    }

    @Test
    fun `close stops Mihomo before shutdown and platform detach`() {
        val events = mutableListOf<String>()
        val runtime = runtime(Any(), events)
        runtime.start("yaml")
        events.clear()

        runtime.close()
        runtime.close()

        assertEquals(listOf("stop-tun", "shutdown", "detach"), events)
    }

    @Test
    fun `close cancels a blocked physically protected preparation before the startup lock`() {
        val preparing = CountDownLatch(1)
        val cancelled = CountDownLatch(1)
        val release = CountDownLatch(1)
        val events = CopyOnWriteArrayList<String>()
        val runtime = runtime(Any(), events, prepare = {
            assertTrue(AndroidMihomoPlatformBridge.protectSocket(7))
            preparing.countDown()
            check(release.await(5, TimeUnit.SECONDS))
            // The HTTP response raced Stop and even returned success.
        }, cancel = { cancelled.countDown() })
        val result = AtomicReference<Throwable?>()
        val start = Thread { result.set(runCatching { runtime.start("cold providers + ASN") }.exceptionOrNull()) }
        start.start()
        assertTrue(preparing.await(2, TimeUnit.SECONDS))
        val stop = Thread { runtime.close() }.apply { start() }
        try {
            assertTrue("cancel waited for startup", cancelled.await(500, TimeUnit.MILLISECONDS))
        } finally {
            release.countDown()
            start.join(2000)
            stop.join(2000)
        }
        assertFalse(start.isAlive || stop.isAlive)
        assertTrue(result.get() is IllegalStateException)
        assertFalse(AndroidMihomoPlatformBridge.hasOwnerForTests())
        assertEquals(listOf("dns:192.0.2.53", "dns:"), events)
    }

    private fun runtime(
        owner: Any,
        events: MutableList<String>,
        prepare: (String) -> Unit = {
            assertTrue(AndroidMihomoPlatformBridge.protectSocket(7))
            events += "prepare:$it"
        },
        cancel: () -> Unit = {},
        startTun: (Int) -> Unit = { events += "start-tun:$it" },
        stopTun: () -> Unit = { events += "stop-tun" },
        shutdown: () -> Unit = { events += "shutdown" },
        reportStartStage: (AndroidMihomoNativeStartStage) -> Unit = {},
    ) = AndroidMihomoEngineRuntimeHandle(
        platformOwner = owner,
        attachPlatform = { assertSame(owner, it); events += "attach" },
        detachPlatform = { assertSame(owner, it); events += "detach" },
        withBootstrapPlatform = { token, _, action ->
            AndroidMihomoPlatformBridge.withBootstrap(token, { fd -> fd == 7 }, listOf("192.0.2.53"), { dns ->
                events += "dns:$dns"
            }, action)
        },
        beginPreparation = { AndroidMihomoConfigPreparation(prepare, { events += "load:$it" }, cancel) },
        reloadConfig = { events += "reload:$it" },
        openTun = { events += "open-tun"; 42 },
        startTun = startTun,
        releaseTunAfterFailedStart = { events += "release-failed-tun" },
        stopTun = stopTun,
        shutdown = shutdown,
        reportStartStage = reportStartStage,
    )
}

private class RecordingEngineHandle(
    private val events: MutableList<String>,
    private val name: String = "engine",
    private val startFailure: Throwable? = null,
    private val onStart: () -> Unit = {},
    private val closeFailure: Throwable? = null,
    private val onClose: () -> Unit = {},
) : AndroidEngineRuntimeHandle {
    var starts = 0
        private set
    val reloads = mutableListOf<String>()
    var stops = 0
        private set
    var closes = 0
        private set

    override fun start(config: String) {
        starts += 1
        events += "$name-start:$config"
        onStart()
        startFailure?.let { throw it }
    }

    override fun reload(config: String, profileID: String?) {
        reloads += config
        events += "$name-reload:$config"
    }

    override fun close() {
        stops += 1
        events += "$name-stop"
        onClose()
        closes += 1
        events += "$name-close"
        closeFailure?.let { throw it }
    }
}

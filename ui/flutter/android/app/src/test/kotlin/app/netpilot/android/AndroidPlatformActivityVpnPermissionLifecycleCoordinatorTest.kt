package app.netpilot.android

import java.util.ArrayDeque
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlin.concurrent.thread
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformActivityVpnPermissionLifecycleCoordinatorTest {
    @Test
    fun `same Activity generation admits a second permission callback after the first drains`() {
        val callbacks = AndroidPlatformActivityVpnPermissionCallbackBuffer()

        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Buffered,
            callbacks.capture(REQUEST_CODE, granted = false),
        )
        val first = requireNotNull(callbacks.pending())
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Duplicate,
            callbacks.capture(REQUEST_CODE, granted = false),
        )
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.RejectedConflict,
            callbacks.capture(REQUEST_CODE, granted = true),
        )

        assertTrue(callbacks.complete(first))
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Buffered,
            callbacks.capture(REQUEST_CODE + 1, granted = true),
        )
        assertEquals(
            AndroidPlatformActivityVpnPermissionPendingCallback(
                requestCode = REQUEST_CODE + 1,
                granted = true,
            ),
            callbacks.pending(),
        )
    }

    @Test
    fun `production cold bootstrap remains eligible beyond legacy ten second deadline`() {
        val deadlines = ManualDeadlinePort()
        val owner = AndroidActivityAsyncOwner(
            ownerName = "permission-production-budget-test",
            startTimeoutMs = AndroidPlatformActivityVpnPermissionLifecycleBudgets.START_TIMEOUT_MS,
            runningTimeoutMs = AndroidPlatformActivityVpnPermissionLifecycleBudgets.RUNNING_TIMEOUT_MS,
            deadlines = deadlines,
        )
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val loaderFailure = CountDownLatch(1)
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = {
                entered.countDown()
                release.await()
                error("transient cold bootstrap failure")
            },
            asyncOwner = owner,
            retryScheduler = AndroidPlatformActivityVpnPermissionRetryScheduler { _, _ -> false },
            reporter = AndroidPlatformActivityVpnPermissionLifecycleReporter { event ->
                if (
                    event is AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure &&
                    event.failure !is AndroidPlatformActivityVpnPermissionAsyncTerminalException
                ) {
                    loaderFailure.countDown()
                }
            },
        )
        val generation = coordinator.created(unusedLauncher())
        coordinator.frameworkCreated(generation)
        coordinator.resumed(generation)
        assertTrue(entered.await(1, TimeUnit.SECONDS))

        deadlines.advanceBy(LEGACY_RUNNING_TIMEOUT_MS + 1L)

        assertEquals(AndroidActivityAsyncOwnerState.Open, owner.snapshot().state)
        assertEquals(0L, owner.snapshot().runningTimeoutCount)
        assertTrue(coordinator.launchEligible(generation))
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Buffered,
            coordinator.captureCallback(generation, REQUEST_CODE, granted = true),
        )

        release.countDown()
        assertTrue(loaderFailure.await(1, TimeUnit.SECONDS))
        assertTrue(waitUntil { owner.snapshot().active == null })
        assertEquals(AndroidActivityAsyncOwnerState.Open, owner.snapshot().state)
        coordinator.close()
    }

    @Test
    fun `super create window buffers first callback and bootstrap retries only in background`() {
        val owner = owner("permission-bootstrap-test")
        val loads = AtomicInteger(0)
        val loadThreads = mutableListOf<String>()
        val failures = CountDownLatch(4)
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = {
                synchronized(loadThreads) { loadThreads += Thread.currentThread().name }
                loads.incrementAndGet()
                error("database unavailable")
            },
            asyncOwner = owner,
            reporter = AndroidPlatformActivityVpnPermissionLifecycleReporter { event ->
                if (event is AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure) {
                    failures.countDown()
                }
            },
        )
        val generation = coordinator.created(unusedLauncher())

        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Buffered,
            coordinator.captureCallback(generation, REQUEST_CODE, granted = true),
        )
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Duplicate,
            coordinator.captureCallback(generation, REQUEST_CODE, granted = true),
        )
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.RejectedConflict,
            coordinator.captureCallback(generation, REQUEST_CODE, granted = false),
        )
        // First accepted value remains authoritative after the conflicting duplicate.
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Duplicate,
            coordinator.captureCallback(generation, REQUEST_CODE, granted = true),
        )
        assertEquals(0, loads.get())

        coordinator.frameworkCreated(generation)

        assertTrue(failures.await(2, TimeUnit.SECONDS))
        assertEquals(4, loads.get())
        assertTrue(loadThreads.all { it == "permission-bootstrap-test-worker" })
        assertTrue(loadThreads.none { it == Thread.currentThread().name })
        coordinator.destroyed(generation)
        coordinator.close()
    }

    @Test
    fun `destroy wins queued bootstrap and invalidates early callback without Store access`() {
        val execution = ManualExecutionPort()
        val loads = AtomicInteger(0)
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = {
                loads.incrementAndGet()
                error("must not load after destroy")
            },
            asyncOwner = owner("permission-destroy-test", execution),
        )
        val generation = coordinator.created(unusedLauncher())
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Buffered,
            coordinator.captureCallback(generation, REQUEST_CODE, granted = true),
        )
        coordinator.frameworkCreated(generation)
        coordinator.resumed(generation)
        assertEquals(1, execution.size)

        coordinator.destroyed(generation)
        assertFalse(coordinator.launchEligible(generation))
        execution.runAll()

        assertEquals(0, loads.get())
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.RejectedStaleLifecycle,
            coordinator.captureCallback(generation, REQUEST_CODE, granted = true),
        )
    }

    @Test
    fun `destroy bypasses pending retry backoff and invalidates delayed retry token`() {
        val execution = ManualExecutionPort()
        val loads = AtomicInteger(0)
        var delayedRetry: (() -> Unit)? = null
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = {
                loads.incrementAndGet()
                error("database unavailable")
            },
            asyncOwner = owner("permission-retry-test", execution),
            retryScheduler = AndroidPlatformActivityVpnPermissionRetryScheduler { _, action ->
                delayedRetry = action
                true
            },
        )
        val generation = coordinator.created(unusedLauncher())
        coordinator.frameworkCreated(generation)
        execution.runAll()
        assertEquals(1, loads.get())
        assertTrue(delayedRetry != null)

        coordinator.destroyed(generation)
        assertEquals(1, execution.size)
        execution.runAll()
        delayedRetry?.invoke()
        execution.runAll()

        assertEquals(1, loads.get())
        assertFalse(coordinator.launchEligible(generation))
    }

    @Test
    fun `parallel lifecycle events coalesce bootstrap and never run two loaders concurrently`() {
        val asyncOwner = owner("permission-parallel-test", runningTimeoutMs = 5_000L)
        val firstEntered = CountDownLatch(1)
        val releaseFirst = CountDownLatch(1)
        val retryRejected = CountDownLatch(1)
        val loads = AtomicInteger(0)
        val concurrent = AtomicInteger(0)
        val maxConcurrent = AtomicInteger(0)
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = {
                val active = concurrent.incrementAndGet()
                maxConcurrent.accumulateAndGet(active) { current, candidate ->
                    maxOf(current, candidate)
                }
                try {
                    if (loads.incrementAndGet() == 1) {
                        firstEntered.countDown()
                        releaseFirst.await()
                    }
                    error("bootstrap unavailable")
                } finally {
                    concurrent.decrementAndGet()
                }
            },
            asyncOwner = asyncOwner,
            retryScheduler = AndroidPlatformActivityVpnPermissionRetryScheduler { _, _ ->
                retryRejected.countDown()
                false
            },
        )
        val generation = coordinator.created(unusedLauncher())
        coordinator.frameworkCreated(generation)
        assertTrue(firstEntered.await(1, TimeUnit.SECONDS))

        val callers = listOf(
            thread { coordinator.resumed(generation) },
            thread { coordinator.paused(generation) },
            thread { coordinator.resumed(generation) },
        )
        callers.forEach(Thread::join)
        releaseFirst.countDown()

        assertTrue(retryRejected.await(1, TimeUnit.SECONDS))
        assertEquals(1, maxConcurrent.get())
        assertEquals(2, loads.get())
        coordinator.destroyed(generation)
        coordinator.close()
    }

    @Test
    fun `synchronous executor is rejected before composition loader can run`() {
        val loads = AtomicInteger(0)
        val synchronousFailure = CountDownLatch(1)
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = {
                loads.incrementAndGet()
                error("must stay unreachable")
            },
            asyncOwner = owner(
                "permission-synchronous-test",
                SynchronousExecutionPort(),
            ),
            reporter = AndroidPlatformActivityVpnPermissionLifecycleReporter { event ->
                if (
                    event is AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure &&
                    (event.failure as? AndroidPlatformActivityVpnPermissionAsyncTerminalException)
                        ?.terminal?.kind ==
                        AndroidActivityAsyncTerminalKind.RejectedSynchronousExecution
                ) {
                    synchronousFailure.countDown()
                }
            },
        )
        val generation = coordinator.created(unusedLauncher())

        coordinator.frameworkCreated(generation)

        assertTrue(synchronousFailure.await(1, TimeUnit.SECONDS))
        assertEquals(0, loads.get())
    }

    @Test
    fun `accepted never run lifecycle claim reports terminal without touching Store`() {
        val execution = ManualExecutionPort()
        val loads = AtomicInteger(0)
        val failure = TerminalFailureCapture()
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = {
                loads.incrementAndGet()
                error("Store must remain unreachable")
            },
            asyncOwner = owner(
                name = "permission-never-started-test",
                execution = execution,
                startTimeoutMs = 20L,
            ),
            reporter = AndroidPlatformActivityVpnPermissionLifecycleReporter(failure::capture),
        )
        val generation = coordinator.created(unusedLauncher())

        coordinator.frameworkCreated(generation)

        assertEquals(
            AndroidActivityAsyncTerminalKind.StartDeadlineExceeded,
            failure.await().terminal.kind,
        )
        assertEquals(0, loads.get())
        assertEquals(0, execution.size)
        coordinator.close()
    }

    @Test
    fun `running timeout poisons exact lifecycle generation and fences late loader failure`() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val asyncFailure = TerminalFailureCapture()
        val allFailures = AtomicInteger(0)
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = {
                entered.countDown()
                awaitIgnoringInterrupts(release)
                error("late loader failure")
            },
            asyncOwner = owner(
                name = "permission-running-timeout-test",
                runningTimeoutMs = 30L,
            ),
            reporter = AndroidPlatformActivityVpnPermissionLifecycleReporter { event ->
                if (event is AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure) {
                    allFailures.incrementAndGet()
                    asyncFailure.capture(event)
                }
            },
        )
        val generation = coordinator.created(unusedLauncher())
        coordinator.frameworkCreated(generation)
        assertTrue(entered.await(1, TimeUnit.SECONDS))

        assertEquals(
            AndroidActivityAsyncTerminalKind.RunningDeadlineExceededOutcomeUnknown,
            asyncFailure.await().terminal.kind,
        )
        assertFalse(coordinator.launchEligible(generation))
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.RejectedStaleLifecycle,
            coordinator.captureCallback(generation, REQUEST_CODE, granted = true),
        )

        release.countDown()
        Thread.sleep(30L)
        assertEquals(1, allFailures.get())
        coordinator.close()
    }

    private fun unusedLauncher() = AndroidActivityVpnPermissionLauncher {
        error("framework launcher is unreachable without a composition")
    }

    private fun owner(
        name: String,
        execution: AndroidActivityAsyncExecutionPort =
            AndroidActivityAsyncBoundedExecutionPort("$name-worker"),
        startTimeoutMs: Long = 1_000L,
        runningTimeoutMs: Long = 1_000L,
    ) = AndroidActivityAsyncOwner(
        ownerName = name,
        startTimeoutMs = startTimeoutMs,
        runningTimeoutMs = runningTimeoutMs,
        execution = execution,
    )

    private open class ManualExecutionPort : AndroidActivityAsyncExecutionPort {
        protected val tasks = ArrayDeque<AndroidBoundedAsyncTask>()

        override fun execute(task: AndroidBoundedAsyncTask) {
            tasks.addLast(task)
        }

        val size: Int
            get() = tasks.size

        fun runAll() {
            while (tasks.isNotEmpty()) tasks.removeFirst().run()
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = tasks.remove(task)

        override fun recoverAfterNeverStartedTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.Rotated

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.Rotated

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = buildList {
            while (tasks.isNotEmpty()) add(tasks.removeFirst())
        }

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private class SynchronousExecutionPort : ManualExecutionPort() {
        override fun execute(task: AndroidBoundedAsyncTask) {
            task.run()
        }
    }

    private class ManualDeadlinePort : AndroidActivityAsyncDeadlinePort {
        private val lock = Any()
        private var nowMs = 0L
        private var closed = false
        private val tasks = mutableListOf<ScheduledDeadline>()

        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidBoundedDeadlineHandle? = synchronized(lock) {
            if (closed) return@synchronized null
            val deadline = ScheduledDeadline(nowMs + delayMs.coerceAtLeast(0L), action)
            tasks += deadline
            object : AndroidBoundedDeadlineHandle {
                override fun cancelAndAwait(timeoutMs: Long): Boolean = synchronized(lock) {
                    deadline.cancelled = true
                    true
                }
            }
        }

        fun advanceBy(deltaMs: Long) {
            require(deltaMs >= 0L)
            val ready = synchronized(lock) {
                nowMs += deltaMs
                tasks.filter { !it.cancelled && it.atMs <= nowMs }
                    .also { due -> due.forEach { it.cancelled = true } }
            }
            ready.sortedBy(ScheduledDeadline::atMs).forEach { it.action() }
        }

        override fun shutdownNow() = synchronized(lock) {
            closed = true
            tasks.forEach { it.cancelled = true }
        }

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        private data class ScheduledDeadline(
            val atMs: Long,
            val action: () -> Unit,
            var cancelled: Boolean = false,
        )
    }

    private class TerminalFailureCapture {
        private val latch = CountDownLatch(1)
        @Volatile
        private var failure: AndroidPlatformActivityVpnPermissionAsyncTerminalException? = null

        fun capture(event: AndroidPlatformActivityVpnPermissionLifecycleEvent) {
            val terminalFailure =
                (event as? AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure)
                    ?.failure as? AndroidPlatformActivityVpnPermissionAsyncTerminalException
                    ?: return
            failure = terminalFailure
            latch.countDown()
        }

        fun await(): AndroidPlatformActivityVpnPermissionAsyncTerminalException {
            assertTrue(latch.await(2, TimeUnit.SECONDS))
            return checkNotNull(failure)
        }
    }

    private fun awaitIgnoringInterrupts(latch: CountDownLatch) {
        var interrupted = false
        while (true) {
            try {
                latch.await()
                break
            } catch (_: InterruptedException) {
                interrupted = true
            }
        }
        if (interrupted) Thread.currentThread().interrupt()
    }

    private fun waitUntil(timeoutMs: Long = 1_000L, predicate: () -> Boolean): Boolean {
        val deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(timeoutMs)
        while (System.nanoTime() < deadline) {
            if (predicate()) return true
            Thread.yield()
        }
        return predicate()
    }

    private companion object {
        const val REQUEST_CODE = 0x5001
        const val LEGACY_RUNNING_TIMEOUT_MS = 10_000L
    }
}

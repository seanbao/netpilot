package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformVpnServiceExactOwnerRuntimeTest {
    @Test
    fun recoveryKeepsTheExactOfflineOwnerAndStillAllowsExplicitRelease() {
        for (cleanup in listOf(false, true)) {
            val resources = FakeResources()
            val runtime = runtime(resources)
            assertSucceeded(runtime.start(startCommand()), DESIRED_OWNER, null)
            resources.waiting = true
            assertEquals(
                AndroidVpnServiceDurableOwnerObservation.Active(DESIRED_OWNER),
                observeDurableRecoveryOwnerWithoutActivation(true, runtime::snapshotOwner),
            )
            val rejected = runtime.reload(reloadCommand())
            assertTrue(rejected is AndroidPlatformVpnServiceNativeRuntimeOutcome.RejectedBeforeDispatch)
            assertEquals(DESIRED_OWNER, runtime.snapshotOwner())
            assertThrows(IllegalStateException::class.java, resources.snapshot()::requireCompleteOwner)
            val result = if (cleanup) runtime.cleanup(cleanupCommand()) else runtime.stop(stopCommand())
            assertSucceeded(result, null, DESIRED_OWNER)
            assertNull(runtime.snapshotOwner())
            assertEquals(listOf("start", "release"), resources.calls)
        }
    }

    @Test
    fun handoffDoesNotPublishANewOwnerOrPoisonARetryAfterReconnection() {
        val incomplete = runtime(FakeResources(waiting = true))
        assertTrue(incomplete.start(startCommand()) is AndroidPlatformVpnServiceNativeRuntimeOutcome.Uncertain)
        val resources = FakeResources()
        val runtime = runtime(resources)
        assertSucceeded(runtime.start(startCommand()), DESIRED_OWNER, null)
        resources.waiting = true
        assertTrue(runtime.reload(reloadCommand()) is AndroidPlatformVpnServiceNativeRuntimeOutcome.RejectedBeforeDispatch)
        resources.waiting = false
        assertSucceeded(runtime.reload(reloadCommand()), RELOADED_OWNER, null)
        assertEquals(listOf("start", "reload"), resources.calls)
    }

    @Test
    fun retainedOwnershipRejectsPartialOrMixedResources() {
        val retained = fullEvidence(DESIRED_OWNER).copy(networkReady = false, networkHandoffPending = true)
        assertEquals(DESIRED_OWNER, retained.requireRetainedOwner())
        for (invalid in listOf(
            retained.copy(networkMonitorRunning = false),
            retained.copy(networkReady = true),
            retained.copy(networkHandoffPending = false),
            retained.copy(tunGeneration = null),
            retained.copy(pendingTunGeneration = 2),
            retained.copy(closingTunGeneration = 1),
            retained.copy(tunOwner = OTHER_REF),
            retained.copy(monitorOwner = OTHER_REF),
            retained.copy(commandOwner = OTHER_REF),
            retained.copy(selfExcludedFromVpn = true),
            retained.copy(resourceRevision = 3),
            emptyEvidence().copy(networkHandoffPending = true),
        )) {
            assertThrows(IllegalStateException::class.java, invalid::requireRetainedOwner)
        }
    }

    @Test
    fun `five native kinds move only between complete artifact owners`() {
        val resources = FakeResources()
        val runtime = runtime(resources)

        assertSucceeded(runtime.start(startCommand()), DESIRED_OWNER, null)
        assertEquals(DESIRED_OWNER, runtime.snapshotOwner())

        assertSucceeded(runtime.reload(reloadCommand()), RELOADED_OWNER, null)
        assertEquals(RELOADED_OWNER, runtime.snapshotOwner())

        assertSucceeded(runtime.rollback(rollbackCommand()), DESIRED_OWNER, null)
        assertEquals(DESIRED_OWNER, runtime.snapshotOwner())

        assertSucceeded(runtime.stop(stopCommand()), null, DESIRED_OWNER)
        assertNull(runtime.snapshotOwner())

        assertSucceeded(runtime.start(startCommand()), DESIRED_OWNER, null)
        assertSucceeded(runtime.cleanup(cleanupCommand()), null, DESIRED_OWNER)
        assertNull(runtime.snapshotOwner())
        assertEquals(listOf("start", "reload", "rollback", "release", "start", "release"), resources.calls)
    }

    @Test
    fun `partial resources and owner drift are permanently uncertain`() {
        val partial = FakeResources(partialAfterOperation = true)
        val partialRuntime = runtime(partial)

        val start = partialRuntime.start(startCommand())

        assertTrue(start is AndroidPlatformVpnServiceNativeRuntimeOutcome.Uncertain)
        assertThrows(IllegalStateException::class.java, partialRuntime::snapshotOwner)
        partial.partialAfterOperation = false
        partial.physicalOwner = DESIRED_OWNER
        assertThrows(IllegalStateException::class.java, partialRuntime::snapshotOwner)

        val drifted = FakeResources(physicalOwner = DESIRED_OWNER)
        val driftedRuntime = runtime(drifted)
        val drift = driftedRuntime.start(startCommand())
        assertTrue(drift is AndroidPlatformVpnServiceNativeRuntimeOutcome.Uncertain)
        assertTrue(drifted.calls.isEmpty())
    }

    @Test
    fun `rejection before dispatch is retryable and does not poison owner evidence`() {
        val resources = FakeResources()
        var reject = true
        val runtime = AndroidPlatformVpnServiceExactOwnerRuntime(
            resources = resources,
            operationRunner = AndroidPlatformVpnServiceNativeOperationRunner { _, operation ->
                if (reject) {
                    AndroidPlatformVpnServiceNativeOperationResult.RejectedBeforeDispatch("lane busy")
                } else {
                    operation()
                    AndroidPlatformVpnServiceNativeOperationResult.Completed
                }
            },
            witnessFactory = Witnesses(),
        )

        val rejected = runtime.start(startCommand())

        assertTrue(rejected is AndroidPlatformVpnServiceNativeRuntimeOutcome.RejectedBeforeDispatch)
        assertNull(runtime.snapshotOwner())
        assertTrue(resources.calls.isEmpty())
        reject = false
        assertSucceeded(runtime.start(startCommand()), DESIRED_OWNER, null)
    }

    @Test
    fun `accepted uncertain call stays poisoned even after a late physical completion`() {
        val resources = FakeResources()
        val runtime = AndroidPlatformVpnServiceExactOwnerRuntime(
            resources = resources,
            operationRunner = AndroidPlatformVpnServiceNativeOperationRunner { _, operation ->
                operation()
                AndroidPlatformVpnServiceNativeOperationResult.OutcomeUncertain(
                    "completion acknowledgement was lost",
                )
            },
            witnessFactory = Witnesses(),
        )

        val result = runtime.start(startCommand())

        assertTrue(result is AndroidPlatformVpnServiceNativeRuntimeOutcome.Uncertain)
        assertEquals(DESIRED_OWNER, resources.physicalOwner)
        assertThrows(IllegalStateException::class.java, runtime::snapshotOwner)
        assertFalse(runtime.confirmsOwner(DESIRED_CURSOR.ref))
    }

    @Test
    fun `settled Start exception with exact empty resources is terminal and retryable`() {
        val resources = FakeResources(
            startFailure = IllegalStateException("mihomo rejected config"),
        )
        val runtime = AndroidPlatformVpnServiceExactOwnerRuntime(
            resources = resources,
            operationRunner = AndroidPlatformVpnServiceSettlingNativeOperationRunner(
                dispatcher = dispatcher { _, action -> action(); true },
            ),
            witnessFactory = Witnesses(),
        )

        val failed = runtime.start(startCommand())

        assertTrue(failed is AndroidPlatformVpnServiceNativeRuntimeOutcome.FailedTerminal)
        failed as AndroidPlatformVpnServiceNativeRuntimeOutcome.FailedTerminal
        assertNull(failed.observedOwner)
        assertTrue(failed.detail.contains("mihomo rejected config"))
        assertNull(runtime.snapshotOwner())

        resources.startFailure = null
        assertSucceeded(runtime.start(startCommand()), DESIRED_OWNER, null)
    }

    @Test
    fun `abandon failure is observable and cannot restore poisoned authority`() {
        val failure = IllegalStateException("injected physical abandon failure")
        val resources = FakeResources(
            physicalOwner = DESIRED_OWNER,
            abandonFailure = failure,
        )
        val runtime = runtime(resources)

        val observed = assertThrows(IllegalStateException::class.java, runtime::abandon)

        assertEquals(failure, observed)
        assertEquals(listOf("abandon"), resources.calls)
        assertThrows(IllegalStateException::class.java, runtime::snapshotOwner)
    }

    @Test
    fun `external callback poisons immediately without waiting for a blocked native call`() {
        val resources = FakeResources()
        val operationEntered = CountDownLatch(1)
        val releaseOperation = CountDownLatch(1)
        val runtime = AndroidPlatformVpnServiceExactOwnerRuntime(
            resources = resources,
            operationRunner = AndroidPlatformVpnServiceNativeOperationRunner { _, operation ->
                operationEntered.countDown()
                assertTrue(releaseOperation.await(1, TimeUnit.SECONDS))
                operation()
                AndroidPlatformVpnServiceNativeOperationResult.Completed
            },
            witnessFactory = Witnesses(),
        )
        val executor = Executors.newSingleThreadExecutor()
        try {
            val result = executor.submit<AndroidPlatformVpnServiceNativeRuntimeOutcome> {
                runtime.start(startCommand())
            }
            assertTrue(operationEntered.await(1, TimeUnit.SECONDS))

            val callbackStarted = System.nanoTime()
            runtime.markExternalUncertainty("engine callback raced native completion")
            val callbackElapsedMs = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - callbackStarted)

            assertTrue("callback blocked for ${callbackElapsedMs}ms", callbackElapsedMs < 100)
            val poisonedDuringOperation =
                observeDurableVpnServiceOwner(runtime::snapshotOwner)
            assertTrue(
                poisonedDuringOperation is AndroidVpnServiceDurableOwnerObservation.Unobservable,
            )
            releaseOperation.countDown()
            assertTrue(result.get(1, TimeUnit.SECONDS) is AndroidPlatformVpnServiceNativeRuntimeOutcome.Uncertain)
            assertThrows(IllegalStateException::class.java, runtime::snapshotOwner)
        } finally {
            releaseOperation.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `concurrent owner observation distinguishes an accepted native operation from poison`() {
        val resources = FakeResources()
        val operationEntered = CountDownLatch(1)
        val releaseOperation = CountDownLatch(1)
        val runtime = AndroidPlatformVpnServiceExactOwnerRuntime(
            resources = resources,
            operationRunner = AndroidPlatformVpnServiceNativeOperationRunner { _, operation ->
                operationEntered.countDown()
                assertTrue(releaseOperation.await(1, TimeUnit.SECONDS))
                operation()
                AndroidPlatformVpnServiceNativeOperationResult.Completed
            },
            witnessFactory = Witnesses(),
        )
        val executor = Executors.newSingleThreadExecutor()
        try {
            val result = executor.submit<AndroidPlatformVpnServiceNativeRuntimeOutcome> {
                runtime.start(startCommand())
            }
            assertTrue(operationEntered.await(1, TimeUnit.SECONDS))

            assertEquals(
                AndroidVpnServiceDurableOwnerObservation.OperationInFlight,
                observeDurableVpnServiceOwner(runtime::snapshotOwner),
            )

            releaseOperation.countDown()
            assertSucceeded(result.get(1, TimeUnit.SECONDS), DESIRED_OWNER, null)
            assertEquals(
                AndroidVpnServiceDurableOwnerObservation.Active(DESIRED_OWNER),
                observeDurableVpnServiceOwner(runtime::snapshotOwner),
            )
        } finally {
            releaseOperation.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `invalid config materialization is terminal without native dispatch`() {
        val resources = FakeResources()
        var runs = 0
        val runtime = AndroidPlatformVpnServiceExactOwnerRuntime(
            resources = resources,
            operationRunner = AndroidPlatformVpnServiceNativeOperationRunner { _, operation ->
                runs += 1
                operation()
                AndroidPlatformVpnServiceNativeOperationResult.Completed
            },
            witnessFactory = Witnesses(),
        )
        val invalid = startCommand().copy(clashPort = 0)

        val result = runtime.start(invalid)

        assertTrue(result is AndroidPlatformVpnServiceNativeRuntimeOutcome.FailedTerminal)
        assertNull((result as AndroidPlatformVpnServiceNativeRuntimeOutcome.FailedTerminal).observedOwner)
        assertEquals(0, runs)
        assertTrue(resources.calls.isEmpty())
        assertNull(runtime.snapshotOwner())
    }

    @Test
    fun `ordinary same-process reload cannot reinterpret an empty runtime as cold recovery`() {
        val resources = FakeResources()
        val runtime = AndroidPlatformVpnServiceExactOwnerRuntime(
            resources = resources,
            operationRunner = AndroidPlatformVpnServiceNativeOperationRunner { _, operation ->
                operation()
                AndroidPlatformVpnServiceNativeOperationResult.Completed
            },
            witnessFactory = Witnesses(),
            serviceIdentity = AndroidPlatformNativeRuntimeServiceIdentity(
                AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"d".repeat(64)}"),
                1,
            ),
        )

        val result = runtime.reload(reloadCommand())

        assertTrue(result is AndroidPlatformVpnServiceNativeRuntimeOutcome.Uncertain)
        assertTrue(resources.calls.isEmpty())
        assertThrows(IllegalStateException::class.java, runtime::snapshotOwner)
    }

    @Test
    fun `resource evidence rejects every partial shape and accepts exact empty or active shapes`() {
        assertNull(emptyEvidence().requireCompleteOwner())
        assertEquals(DESIRED_OWNER, fullEvidence(DESIRED_OWNER).requireCompleteOwner())

        val partials = listOf(
            fullEvidence(DESIRED_OWNER).copy(tunOpen = false),
            fullEvidence(DESIRED_OWNER).copy(tunOwner = OTHER_REF),
            fullEvidence(DESIRED_OWNER).copy(declaredOwner = null),
            fullEvidence(DESIRED_OWNER).copy(networkReady = false),
            fullEvidence(DESIRED_OWNER).copy(resourceRevision = 3),
            emptyEvidence().copy(declaredOwner = DESIRED_OWNER),
            emptyEvidence().copy(networkMonitorRunning = true),
            emptyEvidence().copy(networkReady = true),
        )
        partials.forEach { evidence ->
            assertThrows(IllegalStateException::class.java, evidence::requireCompleteOwner)
        }
    }

    @Test
    fun `settling runner never publishes while an accepted native call can still mutate resources`() {
        var dispatchedActionRan = false
        val rejected = AndroidPlatformVpnServiceSettlingNativeOperationRunner(
            dispatcher = dispatcher { _, _ -> false },
        ).run("rejected") { dispatchedActionRan = true }
        assertTrue(rejected is AndroidPlatformVpnServiceNativeOperationResult.RejectedBeforeDispatch)
        assertFalse(dispatchedActionRan)

        val failed = AndroidPlatformVpnServiceSettlingNativeOperationRunner(
            dispatcher = dispatcher { _, action -> action(); true },
        ).run("failed") { error("native failed") }
        assertTrue(failed is AndroidPlatformVpnServiceNativeOperationResult.FailedAfterDispatch)

        val releaseLateCall = CountDownLatch(1)
        val lateCallFinished = CountDownLatch(1)
        val result = AtomicReference<AndroidPlatformVpnServiceNativeOperationResult?>()
        val runner = AndroidPlatformVpnServiceSettlingNativeOperationRunner(
            dispatcher = dispatcher { _, action ->
                Thread {
                    releaseLateCall.await()
                    action()
                    lateCallFinished.countDown()
                }.apply { isDaemon = true }.start()
                true
            },
        )
        val waitingHost = Thread {
            result.set(runner.run("late") { dispatchedActionRan = true })
        }.apply { isDaemon = true }
        waitingHost.start()
        Thread.sleep(40)
        assertNull(result.get())
        assertFalse(dispatchedActionRan)
        releaseLateCall.countDown()
        assertTrue(lateCallFinished.await(1, TimeUnit.SECONDS))
        waitingHost.join(1_000)
        assertTrue(result.get() is AndroidPlatformVpnServiceNativeOperationResult.Completed)
        assertTrue(dispatchedActionRan)
    }

    @Test
    fun `settling runner terminates when cancellation discards accepted work before start`() {
        val operations = Executors.newSingleThreadExecutor()
        val worker = AndroidTunnelNativeWorker(operations)
        val releaseExecutorBlocker = CountDownLatch(1)
        val operationRan = AtomicBoolean(false)
        val result = AtomicReference<AndroidPlatformVpnServiceNativeOperationResult?>()
        try {
            operations.execute {
                releaseExecutorBlocker.await()
            }
            val waitingHost = Thread {
                result.set(
                    AndroidPlatformVpnServiceSettlingNativeOperationRunner(worker).run("queued") {
                        operationRan.set(true)
                    },
                )
            }.apply { isDaemon = true }
            waitingHost.start()
            val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
            while (worker.state().acceptedOperationCount != 1 && System.nanoTime() < deadline) {
                Thread.yield()
            }
            assertEquals(1, worker.state().acceptedOperationCount)

            val cancellation = worker.cancelOutstandingOperations("VPN permission revoked")

            waitingHost.join(1_000)
            assertTrue(
                result.get() is
                    AndroidPlatformVpnServiceNativeOperationResult.RejectedBeforeDispatch,
            )
            assertFalse(operationRan.get())
            assertEquals(0, worker.state().acceptedOperationCount)
            worker.completeCancellation(cancellation)
        } finally {
            releaseExecutorBlocker.countDown()
            worker.shutdownNow()
        }
    }

    private fun runtime(resources: FakeResources) = AndroidPlatformVpnServiceExactOwnerRuntime(
        resources = resources,
        operationRunner = AndroidPlatformVpnServiceNativeOperationRunner { _, operation ->
            operation()
            AndroidPlatformVpnServiceNativeOperationResult.Completed
        },
        witnessFactory = Witnesses(),
    )

    private fun assertSucceeded(
        result: AndroidPlatformVpnServiceNativeRuntimeOutcome,
        owner: AndroidTunnelArtifactOwner?,
        released: AndroidTunnelArtifactOwner?,
    ) {
        assertTrue(result is AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded)
        result as AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded
        assertEquals(owner, result.observedOwner)
        assertEquals(released, result.releasedOwner)
    }

    private class FakeResources(
        var physicalOwner: AndroidTunnelArtifactOwner? = null,
        var partialAfterOperation: Boolean = false,
        var waiting: Boolean = false,
        var abandonFailure: Throwable? = null,
        var startFailure: Throwable? = null,
    ) : AndroidPlatformVpnServiceExactOwnerResources {
        val calls = mutableListOf<String>()

        override fun snapshot(): AndroidPlatformVpnServiceResourceEvidence {
            val owner = physicalOwner
            if (partialAfterOperation && owner != null) {
                return fullEvidence(owner).copy(runtimeMonitorActive = false)
            }
            if (waiting && owner != null) {
                return fullEvidence(owner).copy(networkReady = false, networkHandoffPending = true)
            }
            return owner?.let(::fullEvidence) ?: emptyEvidence()
        }

        override fun start(command: AndroidPlatformVpnServiceNativeCommand.Start, config: String) {
            assertEquals(DESIRED_CONFIG, config)
            calls += "start"
            startFailure?.let { throw it }
            physicalOwner = command.desiredOwner
        }

        override fun reload(command: AndroidPlatformVpnServiceNativeCommand.Reload, config: String) {
            assertEquals(RELOADED_CONFIG, config)
            calls += "reload"
            physicalOwner = command.desiredOwner
        }

        override fun rollback(command: AndroidPlatformVpnServiceNativeCommand.Rollback, config: String) {
            assertEquals(DESIRED_CONFIG, config)
            calls += "rollback"
            physicalOwner = command.restoredOwner
        }

        override fun release(owner: AndroidTunnelArtifactOwner) {
            assertEquals(owner, physicalOwner)
            calls += "release"
            physicalOwner = null
        }

        override fun abandon() {
            calls += "abandon"
            abandonFailure?.let { throw it }
            physicalOwner = null
        }
    }

    private class Witnesses : () -> String {
        private val sequence = AtomicInteger()
        override fun invoke(): String = "runtime:test-${sequence.incrementAndGet()}"
    }

    private fun dispatcher(
        dispatch: (String, () -> Unit) -> Boolean,
    ): AndroidTunnelNativeDispatcher = object : AndroidTunnelNativeDispatcher {
        override fun dispatchOperation(
            name: String,
            onDiscardedBeforeStart: (String) -> Unit,
            action: () -> Unit,
        ): Boolean = dispatch(name, action)

        override fun cancelOutstandingOperations(reason: String): Long = 1
        override fun completeCancellation(generation: Long) = Unit
        override fun awaitOperationQuiescence(timeoutMs: Long): Boolean = true
        override fun markRestartRequired(reason: String) = Unit
        override fun state() = AndroidTunnelNativeWorkerState(false, "", false, false, "")
    }

    private fun startCommand() = AndroidPlatformVpnServiceNativeCommand.Start(
        DESIRED_OWNER,
        DESIRED_ARTIFACT,
        PROFILE_ID,
        CLASH_PORT,
    )

    private fun reloadCommand() = AndroidPlatformVpnServiceNativeCommand.Reload(
        DESIRED_OWNER,
        DESIRED_ARTIFACT,
        RELOADED_OWNER,
        RELOADED_ARTIFACT,
        PROFILE_ID,
        CLASH_PORT,
    )

    private fun rollbackCommand() = AndroidPlatformVpnServiceNativeCommand.Rollback(
        RELOADED_OWNER,
        RELOADED_ARTIFACT,
        DESIRED_OWNER,
        DESIRED_ARTIFACT,
        PROFILE_ID,
        CLASH_PORT,
    )

    private fun stopCommand() = AndroidPlatformVpnServiceNativeCommand.Stop(
        DESIRED_OWNER,
        STOPPED_CURSOR,
    )

    private fun cleanupCommand() = AndroidPlatformVpnServiceNativeCommand.Cleanup(
        DESIRED_OWNER,
        STOPPED_CURSOR,
    )

    private companion object {
        const val NOW = 44_000_000L
        const val PROFILE_ID = "durable-vpn-profile"
        const val CLASH_PORT = 7890
        const val DESIRED_CONFIG = "{\"revision\":1}"
        const val RELOADED_CONFIG = "{\"revision\":2}"
        val SESSION_REF = AndroidTunnelSessionRef("1".repeat(64), 1)
        val OTHER_REF = AndroidTunnelSessionRef("2".repeat(64), 2)
        val DESIRED_CURSOR = AndroidTunnelSessionCursor(SESSION_REF, 1, NOW)
        val RELOADED_CURSOR = AndroidTunnelSessionCursor(SESSION_REF, 2, NOW + 1)
        val STOPPED_CURSOR = AndroidTunnelSessionCursor(OTHER_REF, 1, NOW + 2)
        val DESIRED_DESCRIPTOR = descriptor(DESIRED_CONFIG, 1)
        val RELOADED_DESCRIPTOR = descriptor(RELOADED_CONFIG, 2)
        val DESIRED_OWNER = AndroidTunnelArtifactOwner(DESIRED_CURSOR, DESIRED_DESCRIPTOR)
        val RELOADED_OWNER = AndroidTunnelArtifactOwner(RELOADED_CURSOR, RELOADED_DESCRIPTOR)
        val DESIRED_ARTIFACT = artifact(DESIRED_CONFIG, DESIRED_DESCRIPTOR)
        val RELOADED_ARTIFACT = artifact(RELOADED_CONFIG, RELOADED_DESCRIPTOR)

        fun emptyEvidence() = AndroidPlatformVpnServiceResourceEvidence(
            resourceRevision = 0,
            declaredOwner = null,
            commandOwner = null,
            monitorOwner = null,
            tunOwner = null,
            commandServerActive = false,
            runtimeMonitorActive = false,
            tunOpen = false,
            networkMonitorRunning = false,
            networkReady = false,
        )

        fun fullEvidence(owner: AndroidTunnelArtifactOwner) =
            AndroidPlatformVpnServiceResourceEvidence(
                resourceRevision = 2,
                declaredOwner = owner,
                commandOwner = owner.sessionCursor.ref,
                monitorOwner = owner.sessionCursor.ref,
                tunOwner = owner.sessionCursor.ref,
                commandServerActive = true,
                runtimeMonitorActive = true,
                tunOpen = true,
                tunGeneration = 1L,
                networkMonitorRunning = true,
                networkReady = true,
            )

        fun descriptor(config: String, generation: Long): AndroidTunnelArtifactDescriptor {
            val bytes = config.toByteArray(StandardCharsets.UTF_8)
            val hash = MessageDigest.getInstance("SHA-256")
                .digest(bytes)
                .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
            return AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(hash, bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(
                    AndroidCoreStateVersion("s1:${"a".repeat(32)}", generation),
                    smartRouting = generation > 1,
                ),
            )
        }

        fun artifact(config: String, descriptor: AndroidTunnelArtifactDescriptor) =
            AndroidPlatformNativeArtifact(descriptor, config.toByteArray(StandardCharsets.UTF_8))
    }
}

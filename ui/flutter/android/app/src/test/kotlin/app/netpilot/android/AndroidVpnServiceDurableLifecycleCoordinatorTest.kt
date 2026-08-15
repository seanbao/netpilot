package app.netpilot.android

import java.util.ArrayDeque
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnServiceDurableLifecycleCoordinatorTest {
    @Test
    fun `production durable start budget outlives the only admitted provisional task`() {
        assertTrue(
            AndroidVpnServiceDurableRetirementPolicy.Production.startTimeoutMs >
                AndroidVpnServiceUnadmittedForegroundCleanupPolicy.Production.totalTimeoutMs,
        )
    }

    @Test
    fun `direct retirement freezes exact key reason and one owner admission`() {
        val fixture = Fixture()

        assertTrue(fixture.coordinator.retire(" service destroyed "))
        assertFalse(fixture.coordinator.retire("later reason"))

        assertEquals(1, fixture.owner.admissionCount)
        assertEquals(DURABLE_KEY, fixture.owner.admittedKey)
        assertEquals(START_TIMEOUT_MS, fixture.owner.startTimeoutMs)
        assertEquals(TOTAL_TIMEOUT_MS, fixture.owner.totalTimeoutMs)
        assertEquals("service destroyed", fixture.coordinator.snapshot().retirementReason)
        assertEquals(
            AndroidVpnServicePhysicalAbandonState.Accepted,
            fixture.coordinator.snapshot().physicalAbandonState,
        )
        assertFalse(fixture.coordinator.canPublishSuccess())
    }

    @Test
    fun `replacement fence closes ingress and post commit retirement admits once`() {
        val fixture = Fixture()
        val reserved = requireNotNull(fixture.coordinator.acquireOperationLease())

        assertTrue(fixture.coordinator.fenceIngress("service replaced"))
        assertEquals(AndroidVpnServiceDurableOperationLeaseState.Released, reserved.state)
        assertEquals(0, fixture.owner.admissionCount)
        assertFalse(fixture.coordinator.acquireOperationLease() != null)

        assertFalse(fixture.coordinator.retire("destroy callback after replacement"))
        assertEquals(1, fixture.owner.admissionCount)
        assertEquals("service replaced", fixture.coordinator.snapshot().retirementReason)
    }

    @Test
    fun `system revoke fences admission lifecycle and native lane before blocked Stop store`() {
        val fixture = Fixture()
        val admission = AndroidVpnServiceDurableAdmissionGate()
        assertNotNull(
            admission.admitServiceStart(
                isCurrentService = true,
                startID = 17,
                source = AndroidVpnServiceDurableStartSource.DurableDispatch,
            ),
        )
        val reserved = requireNotNull(fixture.coordinator.acquireOperationLease())
        val nativeFailures = CopyOnWriteArrayList<String>()
        val nativeWorker = AndroidTunnelNativeWorker(
            reportFailure = { operation, _ -> nativeFailures += operation },
        )
        val cancellation = AndroidVpnServiceExactCancellationGenerationOwner(nativeWorker)
        val stopStoreEntered = CountDownLatch(1)
        val releaseStopStore = CountDownLatch(1)
        val revokeEvents = CopyOnWriteArrayList<String>()
        val executor = Executors.newSingleThreadExecutor()
        try {
            val execution = executor.submit<AndroidVpnServiceRevokeExecution> {
                executeAndroidVpnServiceRevoke(
                    durableControl = admission.close().also { revokeEvents += "admission" },
                    reason = "Android revoked the durable VPN runtime",
                    publishPlatformOwnershipRevoked = {
                        revokeEvents += "platform-owner-revoked"
                    },
                    fenceIngress = { reason ->
                        revokeEvents += "lifecycle"
                        fixture.coordinator.fenceIngress(reason)
                    },
                    fenceNativeLane = { reason ->
                        revokeEvents += "native"
                        cancellation.establish(reason)
                    },
                    invalidateRecovery = { revokeEvents += "recovery" },
                    retireNotificationReplay = { revokeEvents += "notification" },
                    stageDurableStop = {
                        revokeEvents += "store"
                        stopStoreEntered.countDown()
                        check(releaseStopStore.await(5, TimeUnit.SECONDS)) {
                            "injected Stop store remained blocked"
                        }
                        AndroidVpnNotificationStopResult.NoActiveTunnel
                    },
                )
            }

            assertTrue(stopStoreEntered.await(5, TimeUnit.SECONDS))
            assertEquals(
                listOf(
                    "admission",
                    "platform-owner-revoked",
                    "lifecycle",
                    "native",
                    "recovery",
                    "notification",
                    "store",
                ),
                revokeEvents.toList(),
            )
            assertEquals(AndroidVpnServiceDurableOperationLeaseState.Released, reserved.state)
            assertNull(fixture.coordinator.acquireOperationLease())
            assertNull(
                admission.admitServiceStart(
                    isCurrentService = true,
                    startID = 18,
                    source = AndroidVpnServiceDurableStartSource.DurableRecovery,
                ),
            )
            assertTrue(nativeWorker.state().cancelling)
            assertFalse(nativeWorker.dispatchOperation("late-after-revoke") {})
            assertEquals(listOf("operation:late-after-revoke"), nativeFailures.toList())

            releaseStopStore.countDown()
            val result = execution.get(5, TimeUnit.SECONDS)
            assertTrue(result.fence.durableControl)
            assertEquals(
                AndroidVpnNotificationStopResult.NoActiveTunnel,
                result.durableStop.getOrThrow(),
            )
        } finally {
            releaseStopStore.countDown()
            executor.shutdownNow()
            nativeWorker.shutdownNow()
        }
    }

    @Test
    fun `running operation yields AwaitSignal and final lease signals exact ticket outside lock`() {
        val fixture = Fixture(autoResumeOnSignal = true)
        val running = requireNotNull(fixture.coordinator.acquireOperationLease())
        assertTrue(running.tryStart())
        assertTrue(fixture.coordinator.retire("operation active"))

        assertTrue(
            fixture.owner.runAttempt() is AndroidVpnServiceCleanupAttemptResult.AwaitSignal,
        )
        assertTrue(fixture.events.isEmpty())

        running.close()

        assertEquals(AndroidVpnServiceDurableOperationLeaseState.Released, running.state)
        assertEquals(
            listOf(
                AndroidVpnServiceCleanupSignal.OperationLeasesQuiescent,
            ),
            fixture.owner.signals.map { it.second },
        )
        assertEquals(TICKET, fixture.owner.signals.single().first)
        assertEquals(EXPECTED_PHASE_EVENTS, fixture.events)
        assertEquals(
            AndroidVpnServicePhysicalAbandonState.Succeeded,
            fixture.coordinator.snapshot().physicalAbandonState,
        )
    }

    @Test
    fun `duplicate and stale lease release cannot signal a terminal ticket twice`() {
        val fixture = Fixture(autoResumeOnSignal = true)
        val running = requireNotNull(fixture.coordinator.acquireOperationLease())
        assertTrue(running.tryStart())
        fixture.coordinator.retire("operation active")
        fixture.owner.runAttempt()

        running.close()
        running.close()

        assertEquals(1, fixture.owner.signals.size)
        assertEquals(
            AndroidVpnServicePhysicalAbandonState.Succeeded,
            fixture.coordinator.snapshot().physicalAbandonState,
        )
    }

    @Test
    fun `each owner attempt advances only one ordered retirement phase`() {
        val fixture = Fixture()
        fixture.coordinator.retire("ordered cleanup")

        val expected = listOf(
            AndroidVpnServiceDurableRetirementPhase.PoisonRuntime to listOf("revoke"),
            AndroidVpnServiceDurableRetirementPhase.ShutdownCommandExecutor to
                listOf("revoke", "poison"),
            AndroidVpnServiceDurableRetirementPhase.PhysicalAbandon to
                listOf("revoke", "poison", "shutdown"),
            AndroidVpnServiceDurableRetirementPhase.ConfirmOwnerFreeCheckpoint to
                listOf("revoke", "poison", "shutdown", "physical"),
            AndroidVpnServiceDurableRetirementPhase.Completed to EXPECTED_PHASE_EVENTS,
        )
        expected.forEach { (phase, events) ->
            fixture.owner.runAttempt()
            assertEquals(events, fixture.events)
            assertEquals(phase, fixture.coordinator.snapshot().retirementPhase)
        }

        assertEquals(
            AndroidVpnServicePhysicalAbandonState.Succeeded,
            fixture.coordinator.snapshot().physicalAbandonState,
        )
        assertEquals(5, fixture.owner.attemptCount)
    }

    @Test
    fun `retryable logical cleanup autonomously retries under the same ticket`() {
        val fixture = Fixture(logicalFailures = 2)
        fixture.coordinator.retire("logical retry")

        fixture.owner.runUntilTerminal()

        assertEquals(listOf("revoke", "revoke", "revoke"), fixture.events.take(3))
        assertEquals(3, fixture.events.count { it == "revoke" })
        assertEquals(1, fixture.events.count { it == "physical" })
        assertEquals(TICKET, fixture.coordinator.snapshot().cleanupTicket)
        assertEquals(
            AndroidVpnServicePhysicalAbandonState.Succeeded,
            fixture.coordinator.snapshot().physicalAbandonState,
        )
    }

    @Test
    fun `logical cleanup exhaustion is permanent and never reaches physical commit`() {
        val fixture = Fixture(logicalFailures = Int.MAX_VALUE)
        fixture.coordinator.retire("logical exhaustion")

        val terminal = fixture.owner.runUntilTerminal()

        assertTrue(terminal is AndroidVpnServiceCleanupAttemptResult.FailedPermanent)
        assertEquals(3, fixture.events.count { it == "revoke" })
        assertFalse("physical" in fixture.events)
        assertEquals(
            AndroidVpnServicePhysicalAbandonState.Failed,
            fixture.coordinator.snapshot().physicalAbandonState,
        )
        assertTrue(fixture.owner.terminals.single().requiresProcessRestart)
    }

    @Test
    fun `physical failure retries only physical phase after earlier phases commit`() {
        val fixture = Fixture(physicalFailures = 1)
        fixture.coordinator.retire("physical retry")

        fixture.owner.runUntilTerminal()

        assertEquals(1, fixture.events.count { it == "revoke" })
        assertEquals(1, fixture.events.count { it == "poison" })
        assertEquals(1, fixture.events.count { it == "shutdown" })
        assertEquals(2, fixture.events.count { it == "physical" })
        assertEquals(1, fixture.events.count { it == "checkpoint" })
    }

    @Test
    fun `outcome uncertain physical failure is permanent without unsafe replay`() {
        val fixture = Fixture(
            physicalFailures = 1,
            physicalFailureRequiresRestart = true,
        )
        fixture.coordinator.retire("physical outcome uncertain")

        val terminal = fixture.owner.runUntilTerminal()

        assertTrue(terminal is AndroidVpnServiceCleanupAttemptResult.FailedPermanent)
        assertEquals(1, fixture.events.count { it == "physical" })
        assertFalse("checkpoint" in fixture.events)
        assertTrue(fixture.owner.terminals.single().requiresProcessRestart)
    }

    @Test
    fun `checkpoint retry never replays proven physical abandon`() {
        val checkpointFailure = IllegalStateException("checkpoint transient")
        val fixture = Fixture(
            checkpointAttempts = listOf(
                AndroidVpnServiceDurableCheckpointAttempt.RetryableFailure(checkpointFailure),
                AndroidVpnServiceDurableCheckpointAttempt.Completed,
            ),
        )
        fixture.coordinator.retire("checkpoint retry")

        fixture.owner.runUntilTerminal()

        assertEquals(1, fixture.events.count { it == "physical" })
        assertEquals(2, fixture.events.count { it == "checkpoint" })
        assertEquals(
            AndroidVpnServicePhysicalAbandonState.Succeeded,
            fixture.coordinator.snapshot().physicalAbandonState,
        )
    }

    @Test
    fun `permanent checkpoint failure cannot replay physical abandon`() {
        val fixture = Fixture(
            checkpointAttempts = listOf(
                AndroidVpnServiceDurableCheckpointAttempt.FailedPermanent(
                    IllegalStateException("checkpoint exhausted"),
                ),
            ),
        )
        fixture.coordinator.retire("checkpoint permanent")

        val terminal = fixture.owner.runUntilTerminal()

        assertTrue(terminal is AndroidVpnServiceCleanupAttemptResult.FailedPermanent)
        assertEquals(1, fixture.events.count { it == "physical" })
        assertEquals(1, fixture.events.count { it == "checkpoint" })
        assertEquals(
            AndroidVpnServicePhysicalAbandonState.Failed,
            fixture.coordinator.snapshot().physicalAbandonState,
        )
    }

    @Test
    fun `process owner rejection is terminal and repeated retire cannot resubmit`() {
        val fixture = Fixture(rejectAdmission = true)

        assertTrue(fixture.coordinator.retire("capacity exhausted"))
        assertFalse(fixture.coordinator.retire("retry must be owner autonomous"))

        assertEquals(1, fixture.owner.admissionCount)
        assertEquals(
            AndroidVpnServicePhysicalAbandonState.Failed,
            fixture.coordinator.snapshot().physicalAbandonState,
        )
        assertTrue(fixture.owner.terminals.single().requiresProcessRestart)
    }

    @Test
    fun `inline owner completion is not overwritten by late Accepted acknowledgement`() {
        val fixture = Fixture(inlineDrain = true)

        assertTrue(fixture.coordinator.retire("inline owner"))

        assertEquals(EXPECTED_PHASE_EVENTS, fixture.events)
        assertEquals(
            AndroidVpnServicePhysicalAbandonState.Succeeded,
            fixture.coordinator.snapshot().physicalAbandonState,
        )
    }

    @Test
    fun `failure reporter and terminal observer exceptions cannot corrupt terminal state`() {
        val fixture = Fixture(
            logicalFailures = Int.MAX_VALUE,
            reporterThrows = true,
            terminalObserverThrows = true,
        )
        fixture.coordinator.retire("observer containment")

        fixture.owner.runUntilTerminal()

        assertEquals(
            AndroidVpnServicePhysicalAbandonState.Failed,
            fixture.coordinator.snapshot().physicalAbandonState,
        )
        assertEquals(1, fixture.owner.terminals.size)
    }

    @Test
    fun `poisoned owner snapshot is unobservable and never mistaken for empty`() {
        val poisoned = observeDurableVpnServiceOwner { error("runtime is poisoned") }
        val inFlight = observeDurableVpnServiceOwner {
            throw AndroidPlatformVpnServiceNativeOperationInFlightException()
        }
        val empty = observeDurableVpnServiceOwner { null }

        assertTrue(poisoned is AndroidVpnServiceDurableOwnerObservation.Unobservable)
        assertEquals(
            "runtime is poisoned",
            (poisoned as AndroidVpnServiceDurableOwnerObservation.Unobservable).failure.message,
        )
        assertEquals(AndroidVpnServiceDurableOwnerObservation.OperationInFlight, inFlight)
        assertEquals(AndroidVpnServiceDurableOwnerObservation.Empty, empty)
    }

    private class Fixture(
        logicalFailures: Int = 0,
        physicalFailures: Int = 0,
        physicalFailureRequiresRestart: Boolean = false,
        checkpointAttempts: List<AndroidVpnServiceDurableCheckpointAttempt> =
            listOf(AndroidVpnServiceDurableCheckpointAttempt.Completed),
        rejectAdmission: Boolean = false,
        inlineDrain: Boolean = false,
        autoResumeOnSignal: Boolean = false,
        reporterThrows: Boolean = false,
        terminalObserverThrows: Boolean = false,
    ) {
        val events = CopyOnWriteArrayList<String>()
        val failures = CopyOnWriteArrayList<String>()
        private var remainingLogicalFailures = logicalFailures
        private var remainingPhysicalFailures = physicalFailures
        private val checkpointResults = ArrayDeque(checkpointAttempts)
        val owner = ManualProcessOwner(
            rejectAdmission = rejectAdmission,
            inlineDrain = inlineDrain,
            autoResumeOnSignal = autoResumeOnSignal,
        )
        val coordinator = AndroidVpnServiceDurableLifecycleCoordinator(
            cleanupOwner = owner,
            cleanupKey = { DURABLE_KEY },
            revokeLogicalAuthority = {
                events += "revoke"
                if (remainingLogicalFailures > 0) {
                    remainingLogicalFailures -= 1
                    error("logical cleanup failed")
                }
            },
            poisonRuntime = { events += "poison" },
            shutdownCommandExecutor = { events += "shutdown" },
            physicalAbandon = {
                events += "physical"
                if (remainingPhysicalFailures > 0) {
                    remainingPhysicalFailures -= 1
                    error("physical cleanup failed")
                }
            },
            confirmOwnerFreeCheckpoint = {
                events += "checkpoint"
                if (checkpointResults.isEmpty()) {
                    AndroidVpnServiceDurableCheckpointAttempt.Completed
                } else {
                    checkpointResults.removeFirst()
                }
            },
            policy = AndroidVpnServiceDurableRetirementPolicy(
                startTimeoutMs = START_TIMEOUT_MS,
                totalTimeoutMs = TOTAL_TIMEOUT_MS,
                retryDelayMs = RETRY_DELAY_MS,
                maxPhaseAttempts = 3,
            ),
            phaseFailureRequiresProcessRestart = { phase, _ ->
                physicalFailureRequiresRestart &&
                    phase == AndroidVpnServiceDurableRetirementPhase.PhysicalAbandon
            },
            reportFailure = { message, _ ->
                failures += message
                if (reporterThrows) error("reporter failed")
            },
            terminalObserver = {
                if (terminalObserverThrows) error("terminal observer failed")
            },
        )
    }

    private class ManualProcessOwner(
        private val rejectAdmission: Boolean,
        private val inlineDrain: Boolean,
        private val autoResumeOnSignal: Boolean,
    ) : AndroidVpnServiceCleanupProcessOwnerPort {
        override val processEpoch = PROCESS_EPOCH
        var admissionCount = 0
        var attemptCount = 0L
        var admittedKey: AndroidVpnServiceCleanupKey.DurableRetirement? = null
        var startTimeoutMs: Long? = null
        var totalTimeoutMs: Long? = null
        val signals = CopyOnWriteArrayList<
            Pair<AndroidVpnServiceCleanupTaskTicket, AndroidVpnServiceCleanupSignal>
        >()
        val terminals = CopyOnWriteArrayList<AndroidVpnServiceCleanupTerminal>()
        private var executeAttempt:
            ((AndroidVpnServiceCleanupAttemptContext) -> AndroidVpnServiceCleanupAttemptResult)? =
            null
        private var terminalObserver: ((AndroidVpnServiceCleanupTerminal) -> Unit)? = null
        private var waiting = false
        private var terminal = false

        override fun nextServiceInstance(): AndroidVpnServiceCleanupProcessInstance =
            AndroidVpnServiceCleanupProcessInstance(
                processEpoch = processEpoch,
                serviceInstanceID = AndroidVpnServiceProcessInstanceID(1),
            )

        override fun admitProvisional(
            serviceInstance: AndroidVpnServiceCleanupProcessInstance,
            foregroundGeneration: Long,
            startTimeoutMs: Long,
            totalTimeoutMs: Long,
            executeAttempt:
                (AndroidVpnServiceCleanupAttemptContext) -> AndroidVpnServiceCleanupAttemptResult,
            terminalObserver: (AndroidVpnServiceCleanupTerminal) -> Unit,
        ): AndroidVpnServiceCleanupAdmission = error("not used")

        override fun admitDurable(
            key: AndroidVpnServiceCleanupKey.DurableRetirement,
            startTimeoutMs: Long,
            totalTimeoutMs: Long,
            executeAttempt:
                (AndroidVpnServiceCleanupAttemptContext) -> AndroidVpnServiceCleanupAttemptResult,
            terminalObserver: (AndroidVpnServiceCleanupTerminal) -> Unit,
        ): AndroidVpnServiceCleanupAdmission {
            admissionCount += 1
            admittedKey = key
            this.startTimeoutMs = startTimeoutMs
            this.totalTimeoutMs = totalTimeoutMs
            this.executeAttempt = executeAttempt
            this.terminalObserver = terminalObserver
            if (rejectAdmission) {
                val rejected = terminal(
                    kind = AndroidVpnServiceCleanupTerminalKind.RejectedCapacity,
                    detail = "injected capacity rejection",
                )
                terminal = true
                terminals += rejected
                terminalObserver(rejected)
                return AndroidVpnServiceCleanupAdmission.Rejected(rejected)
            }
            if (inlineDrain) runUntilTerminal()
            return AndroidVpnServiceCleanupAdmission.Accepted(TICKET)
        }

        override fun signal(
            ticket: AndroidVpnServiceCleanupTaskTicket,
            signal: AndroidVpnServiceCleanupSignal,
        ): Boolean {
            if (terminal || ticket != TICKET) return false
            signals += ticket to signal
            if (waiting && autoResumeOnSignal) {
                waiting = false
                runUntilTerminal()
            }
            return true
        }

        override fun snapshot(): AndroidVpnServiceCleanupAsyncSnapshot = error("not used")

        fun runAttempt(): AndroidVpnServiceCleanupAttemptResult {
            check(!terminal) { "manual owner task is terminal" }
            attemptCount += 1
            val result = checkNotNull(executeAttempt).invoke(
                AndroidVpnServiceCleanupAttemptContext(
                    ticket = TICKET,
                    key = checkNotNull(admittedKey),
                    attemptID = attemptCount,
                    permit = AndroidVpnServiceCleanupExecutionPermit { !terminal },
                ),
            )
            when (result) {
                AndroidVpnServiceCleanupAttemptResult.Completed -> finish(
                    AndroidVpnServiceCleanupTerminalKind.Succeeded,
                    "completed",
                )
                is AndroidVpnServiceCleanupAttemptResult.FailedPermanent -> finish(
                    AndroidVpnServiceCleanupTerminalKind.FailedPermanent,
                    result.detail,
                )
                is AndroidVpnServiceCleanupAttemptResult.AwaitSignal -> waiting = true
                is AndroidVpnServiceCleanupAttemptResult.RetryAfter -> Unit
            }
            return result
        }

        fun runUntilTerminal(): AndroidVpnServiceCleanupAttemptResult {
            var latest: AndroidVpnServiceCleanupAttemptResult
            do {
                latest = runAttempt()
            } while (latest is AndroidVpnServiceCleanupAttemptResult.RetryAfter)
            return latest
        }

        private fun finish(kind: AndroidVpnServiceCleanupTerminalKind, detail: String) {
            terminal = true
            waiting = false
            val completed = terminal(kind, detail)
            terminals += completed
            checkNotNull(terminalObserver).invoke(completed)
        }

        private fun terminal(
            kind: AndroidVpnServiceCleanupTerminalKind,
            detail: String,
        ) = AndroidVpnServiceCleanupTerminal(
            ticket = TICKET,
            key = checkNotNull(admittedKey),
            kind = kind,
            admittedElapsedMs = 1L,
            terminalElapsedMs = 2L,
            attemptCount = attemptCount,
            coalescedAdmissions = 0L,
            detail = detail,
            requiresProcessRestart = kind != AndroidVpnServiceCleanupTerminalKind.Succeeded,
        )
    }

    private companion object {
        const val START_TIMEOUT_MS = 100L
        const val TOTAL_TIMEOUT_MS = 10_000L
        const val RETRY_DELAY_MS = 5L
        val PROCESS_EPOCH = AndroidPlatformNativeRuntimeProcessEpoch(
            "pe1:" + "41".repeat(32),
        )
        val DURABLE_KEY = AndroidVpnServiceCleanupKey.DurableRetirement(
            processEpoch = PROCESS_EPOCH,
            serviceOwnerGeneration = 7L,
            nativeServiceIdentity = AndroidPlatformNativeRuntimeServiceIdentity(
                processEpoch = PROCESS_EPOCH,
                serviceGeneration = 7L,
            ),
        )
        val TICKET = AndroidVpnServiceCleanupTaskTicket(taskID = 11L, ownerGeneration = 3L)
        val EXPECTED_PHASE_EVENTS = listOf(
            "revoke",
            "poison",
            "shutdown",
            "physical",
            "checkpoint",
        )
    }
}

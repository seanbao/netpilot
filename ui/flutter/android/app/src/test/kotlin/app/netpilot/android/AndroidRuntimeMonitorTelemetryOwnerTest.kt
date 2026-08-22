package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference

class AndroidRuntimeMonitorTelemetryOwnerTest {
    @Test
    fun `production event capacity admits all four work families serially and remains bounded`() {
        val owner = AndroidRuntimeMonitorTelemetryOwner(poisonProcess = { error(it) })
        val lease = attach(owner, "profile-four-families")
        val release = CountDownLatch(1)
        val done = CountDownLatch(4)
        val running = AtomicInteger(0)
        val peak = AtomicInteger(0)
        val completed = java.util.Collections.synchronizedList(mutableListOf<String>())
        val keys = listOf("route-plan-snapshot-install", "native-dns-evidence", "native-target-evidence", "connection-events")
        try {
            keys.forEachIndexed { index, key ->
                val admission = owner.admit(lease, AndroidRuntimeMonitorTelemetryKind.Event, key, { done.countDown() }) {
                    val count = running.incrementAndGet()
                    peak.updateAndGet { maxOf(it, count) }
                    try {
                        if (index == 0) assertTrue(release.await(5, TimeUnit.SECONDS))
                        completed += key
                    } finally { running.decrementAndGet() }
                }
                assertTrue(admission is AndroidRuntimeMonitorTelemetryAdmission.Accepted)
            }
            assertEquals(4, owner.snapshot().activeTasks.size)
            assertTrue(owner.admit(lease, AndroidRuntimeMonitorTelemetryKind.Event, keys[1], {}, {}) is AndroidRuntimeMonitorTelemetryAdmission.Coalesced)
            val extra = owner.admit(lease, AndroidRuntimeMonitorTelemetryKind.Event, "unbounded-extra", {}, {})
            assertEquals(AndroidRuntimeMonitorTelemetryTerminalKind.RejectedCapacity,
                (extra as AndroidRuntimeMonitorTelemetryAdmission.Rejected).kind)
            release.countDown()
            assertTrue(done.await(5, TimeUnit.SECONDS))
            assertEquals(keys, completed)
            assertEquals(1, peak.get())
        } finally {
            release.countDown()
            owner.stop(lease, 500L)
        }
    }

    @Test
    fun `event and probe admissions coalesce by exact key and enforce hard capacity`() {
        val owner = owner(maxEventClaims = 1, maxProbeClaims = 1)
        val lease = attach(owner, "profile-capacity")
        val eventEntered = CountDownLatch(1)
        val releaseEvent = CountDownLatch(1)
        val eventTerminal = CountDownLatch(1)

        val firstEvent = owner.admit(
            lease,
            AndroidRuntimeMonitorTelemetryKind.Event,
            "connections",
            onTerminal = { eventTerminal.countDown() },
        ) {
            eventEntered.countDown()
            assertTrue(releaseEvent.await(5, TimeUnit.SECONDS))
        }
        assertTrue(firstEvent is AndroidRuntimeMonitorTelemetryAdmission.Accepted)
        assertTrue(eventEntered.await(5, TimeUnit.SECONDS))

        val duplicateEvent = owner.admit(
            lease,
            AndroidRuntimeMonitorTelemetryKind.Event,
            "connections",
            onTerminal = {},
            action = {},
        )
        val otherEvent = owner.admit(
            lease,
            AndroidRuntimeMonitorTelemetryKind.Event,
            "other-events",
            onTerminal = {},
            action = {},
        )
        assertTrue(duplicateEvent is AndroidRuntimeMonitorTelemetryAdmission.Coalesced)
        assertEquals(
            AndroidRuntimeMonitorTelemetryTerminalKind.RejectedCapacity,
            (otherEvent as AndroidRuntimeMonitorTelemetryAdmission.Rejected).kind,
        )

        val probeEntered = CountDownLatch(1)
        val releaseProbe = CountDownLatch(1)
        val probeTerminal = CountDownLatch(1)
        val firstProbe = owner.admit(
            lease,
            AndroidRuntimeMonitorTelemetryKind.Probe,
            "example.com",
            onTerminal = { probeTerminal.countDown() },
        ) {
            probeEntered.countDown()
            assertTrue(releaseProbe.await(5, TimeUnit.SECONDS))
        }
        assertTrue(firstProbe is AndroidRuntimeMonitorTelemetryAdmission.Accepted)
        assertTrue(probeEntered.await(5, TimeUnit.SECONDS))
        assertTrue(
            owner.admit(
                lease,
                AndroidRuntimeMonitorTelemetryKind.Probe,
                "example.com",
                onTerminal = {},
                action = {},
            ) is AndroidRuntimeMonitorTelemetryAdmission.Coalesced,
        )
        val otherProbe = owner.admit(
            lease,
            AndroidRuntimeMonitorTelemetryKind.Probe,
            "other.example",
            onTerminal = {},
            action = {},
        )
        assertEquals(
            AndroidRuntimeMonitorTelemetryTerminalKind.RejectedCapacity,
            (otherProbe as AndroidRuntimeMonitorTelemetryAdmission.Rejected).kind,
        )

        releaseEvent.countDown()
        releaseProbe.countDown()
        assertTrue(eventTerminal.await(5, TimeUnit.SECONDS))
        assertTrue(probeTerminal.await(5, TimeUnit.SECONDS))
        val snapshot = owner.snapshot()
        assertEquals(2L, snapshot.acceptedCount)
        assertEquals(2L, snapshot.coalescedCount)
        assertEquals(2L, snapshot.rejectedCount)
        assertEquals(AndroidRuntimeMonitorTelemetryStopKind.Settled, owner.stop(lease, 500L).kind)
    }

    @Test
    fun `accepted task that never starts expires and retires its suspect lane`() {
        val execution = NeverStartingTelemetryExecutionPort()
        val owner = owner(
            eventStartTimeoutMs = 20L,
            eventExecution = execution,
        )
        val lease = attach(owner, "profile-never-started")
        val terminal = AtomicReference<AndroidRuntimeMonitorTelemetryTerminal>()
        val terminalReady = CountDownLatch(1)

        val admission = owner.admit(
            lease,
            AndroidRuntimeMonitorTelemetryKind.Event,
            "connections",
            onTerminal = {
                terminal.set(it)
                terminalReady.countDown()
            },
            action = { error("never-started action must not run") },
        )

        assertTrue(admission is AndroidRuntimeMonitorTelemetryAdmission.Accepted)
        assertTrue(terminalReady.await(5, TimeUnit.SECONDS))
        assertEquals(
            AndroidRuntimeMonitorTelemetryTerminalKind.StartDeadlineExceeded,
            terminal.get().kind,
        )
        assertEquals(1, execution.neverStartedRecoveries.get())
        assertEquals(1L, owner.snapshot().startTimeoutCount)
        assertEquals(1L, owner.snapshot().laneRotationCount)
        assertFalse(owner.isCurrent((admission as AndroidRuntimeMonitorTelemetryAdmission.Accepted).claim))
        assertEquals(lease, owner.snapshot().currentLease)
        assertEquals(AndroidRuntimeMonitorTelemetryStopKind.Settled, owner.stop(lease, 500L).kind)
    }

    @Test
    fun `blocked JNI return after timeout cannot publish and replacement claim succeeds`() {
        val owner = owner(probeRunningTimeoutMs = 100L)
        val firstLease = attach(owner, "profile-jni-old")
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val lateReturned = CountDownLatch(1)
        val timeoutTerminal = CountDownLatch(1)
        val staleCoreCommits = AtomicInteger()

        val first = owner.admit(
            firstLease,
            AndroidRuntimeMonitorTelemetryKind.Probe,
            "blocked.example",
            onTerminal = {
                if (
                    it.kind ==
                    AndroidRuntimeMonitorTelemetryTerminalKind.RunningDeadlineExceededOutcomeUnknown
                ) {
                    timeoutTerminal.countDown()
                }
            },
        ) { claim ->
            entered.countDown()
            awaitIgnoringInterrupt(release)
            if (owner.isCurrent(claim)) staleCoreCommits.incrementAndGet()
            lateReturned.countDown()
        }
        assertTrue(first is AndroidRuntimeMonitorTelemetryAdmission.Accepted)
        assertTrue(entered.await(5, TimeUnit.SECONDS))
        assertTrue(timeoutTerminal.await(5, TimeUnit.SECONDS))
        assertFalse(owner.isCurrent((first as AndroidRuntimeMonitorTelemetryAdmission.Accepted).claim))

        val replacementCommit = AtomicInteger()
        val replacementTerminal = CountDownLatch(1)
        owner.admit(
            firstLease,
            AndroidRuntimeMonitorTelemetryKind.Probe,
            "replacement.example",
            onTerminal = { replacementTerminal.countDown() },
        ) { claim ->
            if (owner.isCurrent(claim)) replacementCommit.incrementAndGet()
        }
        assertTrue(replacementTerminal.await(5, TimeUnit.SECONDS))
        assertEquals(1, replacementCommit.get())

        release.countDown()
        assertTrue(lateReturned.await(5, TimeUnit.SECONDS))
        awaitSnapshot(owner) { it.lateCompletionCount == 1L }
        assertEquals(0, staleCoreCommits.get())
        assertEquals(1L, owner.snapshot().laneRotationCount)
        assertEquals(
            AndroidRuntimeMonitorTelemetryStopKind.Settled,
            owner.stop(firstLease, 500L).kind,
        )
    }

    @Test
    fun `blocked Core receipt returning after stop cannot stage Host snapshot`() {
        val owner = owner(eventRunningTimeoutMs = 5_000L)
        val lease = attach(owner, "profile-core-receipt")
        val coreEntered = CountDownLatch(1)
        val releaseCore = CountDownLatch(1)
        val actionReturned = CountDownLatch(1)
        val snapshots = AtomicInteger()

        val admission = owner.admit(
            lease,
            AndroidRuntimeMonitorTelemetryKind.Event,
            "connections",
            onTerminal = {},
        ) { claim ->
            coreEntered.countDown()
            awaitIgnoringInterrupt(releaseCore)
            if (owner.isCurrent(claim)) snapshots.incrementAndGet()
            actionReturned.countDown()
        }
        assertTrue(admission is AndroidRuntimeMonitorTelemetryAdmission.Accepted)
        assertTrue(coreEntered.await(5, TimeUnit.SECONDS))

        val startedAt = System.nanoTime()
        val stopped = owner.stop(lease, 20L)
        val elapsedMs = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - startedAt)
        assertEquals(AndroidRuntimeMonitorTelemetryStopKind.SettledAfterLaneRotation, stopped.kind)
        assertTrue("elapsed=$elapsedMs", elapsedMs < 1_000L)

        val replacement = attach(owner, "profile-core-replacement")
        releaseCore.countDown()
        assertTrue(actionReturned.await(5, TimeUnit.SECONDS))
        assertEquals(0, snapshots.get())
        assertEquals(AndroidRuntimeMonitorTelemetryStopKind.Settled, owner.stop(replacement, 500L).kind)
    }

    @Test
    fun `second permanently blocked event lane exhausts retirement cap and poisons process`() {
        val poison = mutableListOf<String>()
        val poisonCalled = CountDownLatch(1)
        val owner = owner(
            eventRunningTimeoutMs = 100L,
            poisonProcess = { detail ->
                poison += detail
                poisonCalled.countDown()
            },
        )
        val firstRelease = CountDownLatch(1)
        val firstTimeout = CountDownLatch(1)
        val secondRelease = CountDownLatch(1)
        val secondTimeout = CountDownLatch(1)
        try {
            val firstLease = attach(owner, "profile-poison-1")
            owner.admit(
                firstLease,
                AndroidRuntimeMonitorTelemetryKind.Event,
                "connections",
                onTerminal = {
                    if (it.kind == AndroidRuntimeMonitorTelemetryTerminalKind.RunningDeadlineExceededOutcomeUnknown) {
                        firstTimeout.countDown()
                    }
                },
            ) { awaitIgnoringInterrupt(firstRelease) }
            assertTrue(firstTimeout.await(5, TimeUnit.SECONDS))

            owner.admit(
                firstLease,
                AndroidRuntimeMonitorTelemetryKind.Event,
                "replacement-connections",
                onTerminal = {
                    if (it.kind == AndroidRuntimeMonitorTelemetryTerminalKind.RunningDeadlineExceededOutcomeUnknown) {
                        secondTimeout.countDown()
                    }
                },
            ) { awaitIgnoringInterrupt(secondRelease) }
            assertTrue(secondTimeout.await(5, TimeUnit.SECONDS))
            assertTrue(poisonCalled.await(5, TimeUnit.SECONDS))

            val snapshot = owner.snapshot()
            assertTrue(snapshot.processPoisoned)
            assertEquals(1L, snapshot.laneExhaustionCount)
            assertEquals(1, poison.size)
            val rejected = owner.attach(subject("profile-poison-3")) { true }
            assertTrue(rejected is AndroidRuntimeMonitorTelemetryAttachResult.Rejected)
            assertTrue((rejected as AndroidRuntimeMonitorTelemetryAttachResult.Rejected).processPoisoned)
        } finally {
            firstRelease.countDown()
            secondRelease.countDown()
        }
    }

    @Test
    fun `deadline admission failure rejects before executing any claim`() {
        val execution = NeverStartingTelemetryExecutionPort()
        val owner = owner(
            eventExecution = execution,
            deadlines = RejectingTelemetryDeadlinePort,
        )
        val lease = attach(owner, "profile-deadline-reject")
        val ran = AtomicInteger()

        val admission = owner.admit(
            lease,
            AndroidRuntimeMonitorTelemetryKind.Event,
            "connections",
            onTerminal = {},
        ) { ran.incrementAndGet() }

        assertEquals(
            AndroidRuntimeMonitorTelemetryTerminalKind.RejectedDeadlineLane,
            (admission as AndroidRuntimeMonitorTelemetryAdmission.Rejected).kind,
        )
        assertEquals(0, execution.executions.get())
        assertEquals(0, ran.get())
        assertEquals(AndroidRuntimeMonitorTelemetryStopKind.Settled, owner.stop(lease, 500L).kind)
    }

    private fun owner(
        eventStartTimeoutMs: Long = 250L,
        eventRunningTimeoutMs: Long = 2_000L,
        probeRunningTimeoutMs: Long = 2_000L,
        maxEventClaims: Int = 1,
        maxProbeClaims: Int = 16,
        eventExecution: AndroidRuntimeMonitorTelemetryExecutionPort =
            AndroidRuntimeMonitorTelemetryBoundedExecutionPort(
                threadName = "telemetry-owner-test-events",
                queueCapacity = maxEventClaims,
                maxLiveRetiredLanes = 1,
            ),
        probeExecution: AndroidRuntimeMonitorTelemetryExecutionPort =
            AndroidRuntimeMonitorTelemetryBoundedExecutionPort(
                threadName = "telemetry-owner-test-probes",
                queueCapacity = maxProbeClaims,
                maxLiveRetiredLanes = 1,
            ),
        deadlines: AndroidRuntimeMonitorTelemetryDeadlinePort =
            AndroidRuntimeMonitorTelemetryBoundedDeadlinePort(
                threadName = "telemetry-owner-test-deadlines",
                capacity = 40,
            ),
        poisonProcess: (String) -> Unit = {},
    ) = AndroidRuntimeMonitorTelemetryOwner(
        eventStartTimeoutMs = eventStartTimeoutMs,
        eventRunningTimeoutMs = eventRunningTimeoutMs,
        probeStartTimeoutMs = 250L,
        probeRunningTimeoutMs = probeRunningTimeoutMs,
        maxEventClaims = maxEventClaims,
        maxProbeClaims = maxProbeClaims,
        eventExecution = eventExecution,
        probeExecution = probeExecution,
        deadlines = deadlines,
        poisonProcess = poisonProcess,
    )

    private fun attach(
        owner: AndroidRuntimeMonitorTelemetryOwner,
        profileID: String,
    ): AndroidRuntimeMonitorTelemetryLease {
        val accepted = AtomicReference<AndroidRuntimeMonitorTelemetryLease>()
        val result = owner.attach(subject(profileID)) { lease ->
            accepted.set(lease)
            true
        }
        assertTrue(result is AndroidRuntimeMonitorTelemetryAttachResult.Attached)
        return accepted.get()
    }

    private fun subject(profileID: String) =
        AndroidRuntimeMonitorTelemetrySubject(profileID, null)

    private fun awaitSnapshot(
        owner: AndroidRuntimeMonitorTelemetryOwner,
        predicate: (AndroidRuntimeMonitorTelemetryOwnerSnapshot) -> Boolean,
    ) {
        val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
        while (!predicate(owner.snapshot()) && System.nanoTime() < deadline) {
            Thread.yield()
        }
        assertTrue(owner.snapshot().toString(), predicate(owner.snapshot()))
    }

    private fun awaitIgnoringInterrupt(latch: CountDownLatch) {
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
}

private class NeverStartingTelemetryExecutionPort : AndroidRuntimeMonitorTelemetryExecutionPort {
    val executions = AtomicInteger()
    val neverStartedRecoveries = AtomicInteger()

    override fun execute(task: AndroidBoundedAsyncTask) {
        executions.incrementAndGet()
    }

    override fun remove(task: AndroidBoundedAsyncTask): Boolean = true

    override fun recoverAfterNeverStartedTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult {
        neverStartedRecoveries.incrementAndGet()
        return AndroidBoundedAsyncRecoveryResult.Rotated
    }

    override fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.NotRunning

    override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit
}

private object RejectingTelemetryDeadlinePort : AndroidRuntimeMonitorTelemetryDeadlinePort {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = null
}

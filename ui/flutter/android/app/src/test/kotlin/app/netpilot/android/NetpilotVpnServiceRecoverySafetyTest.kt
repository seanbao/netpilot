package app.netpilot.android

import java.util.concurrent.Executors
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class NetpilotVpnServiceRecoverySafetyTest {
    @Test
    fun `repeated recovery starts join one generation and retain the newest framework start ID`() {
        val generationFence = AndroidVpnServiceDurableStartGenerationFence()
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(generationFence)

        val started = owner.admitOrJoin(11)
        assertTrue(started is AndroidVpnServiceDurableRecoveryStartAdmission.Started)
        val session = started.session
        assertEquals(1L, session.serviceStartGeneration)
        assertEquals(11, requireNotNull(owner.snapshot(session)).latestStartId)

        val joined = owner.admitOrJoin(12)
        assertTrue(joined is AndroidVpnServiceDurableRecoveryStartAdmission.Joined)
        assertSame(session, joined.session)
        assertEquals(1L, joined.session.serviceStartGeneration)
        assertEquals(12, requireNotNull(owner.snapshot(joined.session)).latestStartId)
        assertTrue(owner.isCurrent(session))

        assertEquals(12, owner.completeUnscheduled(session))
        assertFalse(owner.isCurrent(session))
        assertNull(owner.snapshot(session))

        val restarted = owner.admitOrJoin(13)
        assertTrue(restarted is AndroidVpnServiceDurableRecoveryStartAdmission.Started)
        assertEquals(2L, restarted.session.serviceStartGeneration)
    }

    @Test
    fun `unknown takeover high water remains pending for an exact retry`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(1, 11).session
        val running = requireNotNull(
            owner.beginActor(requireNotNull(owner.reserveInitialActor(session))),
        )
        owner.admitOrJoin(2, 12)
        val firstPass = mutableListOf<Long>()

        assertEquals(
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Pending(
                acknowledgedCount = 0,
                pendingCount = 2,
            ),
            owner.acknowledgeRunning(running) { generation ->
                firstPass += generation
                AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Unknown(generation)
            },
        )
        assertEquals(listOf(12L), firstPass)
        assertEquals(2, owner.snapshot().pendingTakeoverRequestCount)

        val retry = mutableListOf<Long>()
        assertEquals(
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered(
                acknowledgedCount = 2,
            ),
            owner.acknowledgeRunning(running) { generation ->
                retry += generation
                AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(generation)
            },
        )
        assertEquals(listOf(12L), retry)
        assertEquals(0, owner.snapshot().pendingTakeoverRequestCount)
    }

    @Test
    fun `real takeover high water covers every owner request and an already covered replay`() {
        val takeover = AndroidDurableRecoveryForegroundTakeoverCoordinator()
        val firstRequest = takeover.registerRequest()
        val secondRequest = takeover.registerRequest()
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(1, firstRequest.generation).session
        val running = requireNotNull(
            owner.beginActor(requireNotNull(owner.reserveInitialActor(session))),
        )
        owner.admitOrJoin(2, secondRequest.generation)

        assertEquals(
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered(2),
            owner.acknowledgeRunning(running) { generation ->
                takeover.acknowledgeRecoveryTakeoverEstablished(generation)
            },
        )
        assertEquals(0, owner.snapshot().pendingTakeoverRequestCount)

        val replayOwner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val replaySession = replayOwner.admitOrJoin(3, firstRequest.generation).session
        val replayRunning = requireNotNull(
            replayOwner.beginActor(requireNotNull(replayOwner.reserveInitialActor(replaySession))),
        )
        assertEquals(
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered(1),
            replayOwner.acknowledgeRunning(replayRunning) { generation ->
                takeover.acknowledgeRecoveryTakeoverEstablished(generation)
            },
        )
        assertEquals(0, replayOwner.snapshot().pendingTakeoverRequestCount)
    }

    @Test
    fun `joined unknown takeover stays pending without allocating another continuation`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(1).session
        requireNotNull(owner.beginActor(requireNotNull(owner.reserveInitialActor(session))))
        owner.admitOrJoin(2, 31)

        assertEquals(
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Pending(
                acknowledgedCount = 0,
                pendingCount = 1,
            ),
            owner.acknowledgeJoined(session) { generation ->
                AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Unknown(generation)
            },
        )
        assertEquals(
            AndroidVpnServiceDurableRecoveryContinuationState.Running,
            owner.snapshot().continuationState,
        )
        assertEquals(1, owner.snapshot().pendingTakeoverRequestCount)
    }

    @Test
    fun `throwing takeover acknowledgement retains the complete pending high water`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(1, 21).session
        val running = requireNotNull(
            owner.beginActor(requireNotNull(owner.reserveInitialActor(session))),
        )
        owner.admitOrJoin(2, 22)
        val expected = IllegalStateException("injected takeover acknowledgement failure")

        val observed = runCatching {
            owner.acknowledgeRunning(running) { generation ->
                check(generation == 22L)
                throw expected
            }
        }.exceptionOrNull()

        assertSame(expected, observed)
        assertEquals(2, owner.snapshot().pendingTakeoverRequestCount)
        val retry = mutableListOf<Long>()
        assertEquals(
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered(
                acknowledgedCount = 2,
            ),
            owner.acknowledgeRunning(running) { generation ->
                retry += generation
                AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(generation)
            },
        )
        assertEquals(listOf(22L), retry)
        assertEquals(0, owner.snapshot().pendingTakeoverRequestCount)
    }

    @Test
    fun `real dispatch supersedes a joined recovery session exactly once`() {
        val generationFence = AndroidVpnServiceDurableStartGenerationFence()
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(generationFence)
        val recovery = owner.admitOrJoin(21).session
        owner.admitOrJoin(22)

        assertEquals(2L, owner.supersedeForDispatch())
        assertFalse(owner.isCurrent(recovery))
        assertNull(owner.completeUnscheduled(recovery))

        val replacement = owner.admitOrJoin(23)
        assertTrue(replacement is AndroidVpnServiceDurableRecoveryStartAdmission.Started)
        assertEquals(3L, replacement.session.serviceStartGeneration)
    }

    @Test
    fun `join storm never allocates a second recovery continuation`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val started = owner.admitOrJoin(1, 1).session
        val initial = requireNotNull(owner.reserveInitialActor(started))

        repeat(100) { offset -> owner.admitOrJoin(offset + 2, (offset + 2).toLong()) }
        assertEquals(
            AndroidVpnServiceDurableRecoveryContinuationState.ActorPending,
            owner.snapshot().continuationState,
        )
        assertEquals(1L, owner.snapshot().continuationSequence)

        val running = requireNotNull(owner.beginActor(initial))
        val acknowledgements = mutableListOf<Long>()
        assertEquals(
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered(
                acknowledgedCount = 101,
            ),
            owner.acknowledgeRunning(running) { generation ->
                acknowledgements += generation
                AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(generation)
            },
        )
        assertEquals(listOf(101L), acknowledgements)

        repeat(100) { offset -> owner.admitOrJoin(offset + 102, (offset + 102).toLong()) }
        assertEquals(
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered(
                acknowledgedCount = 100,
            ),
            owner.acknowledgeJoined(started) { generation ->
                acknowledgements += generation
                AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(generation)
            },
        )
        assertEquals(1L, owner.snapshot().continuationSequence)
        assertEquals(
            AndroidVpnServiceDurableRecoveryContinuationState.Running,
            owner.snapshot().continuationState,
        )
        assertEquals(listOf(101L, 201L), acknowledgements)
    }

    @Test
    fun `joined standby coalesces takeover high water into one follow-up pass`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(1).session
        val preAttach = requireNotNull(
            owner.beginActor(requireNotNull(owner.reserveInitialActor(session))),
        )
        requireNotNull(
            owner.continueRunning(
                preAttach,
                AndroidVpnServiceDurableRecoveryContinuationPhase.Standby,
            ),
        )
        owner.admitOrJoin(2, 41)
        owner.admitOrJoin(3, 42)
        val acknowledgedTargets = mutableListOf<Long>()

        val acknowledgement = owner.acknowledgeJoined(session) { generation ->
            acknowledgedTargets += generation
            AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(generation)
        }

        assertEquals(listOf(42L), acknowledgedTargets)
        assertEquals(
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered(2),
            acknowledgement,
        )
        assertTrue(
            shouldRunJoinedDurableRecoveryPass(
                acknowledgement = acknowledgement,
                snapshot = owner.snapshot(),
                expectedServiceStartGeneration = session.serviceStartGeneration,
            ),
        )

        val replay = owner.acknowledgeJoined(session) {
            error("empty joined acknowledgement must not call the takeover coordinator")
        }
        assertEquals(
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered(0),
            replay,
        )
        assertFalse(
            shouldRunJoinedDurableRecoveryPass(
                acknowledgement = replay,
                snapshot = owner.snapshot(),
                expectedServiceStartGeneration = session.serviceStartGeneration,
            ),
        )
    }

    @Test
    fun `joined takeover never starts a follow-up pass during pre-attach`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(1).session
        requireNotNull(owner.beginActor(requireNotNull(owner.reserveInitialActor(session))))
        owner.admitOrJoin(2, 51)
        val acknowledgement = owner.acknowledgeJoined(session) { generation ->
            AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(generation)
        }

        assertEquals(
            AndroidVpnServiceDurableRecoveryContinuationPhase.PreAttach,
            owner.snapshot().continuationPhase,
        )
        assertFalse(
            shouldRunJoinedDurableRecoveryPass(
                acknowledgement = acknowledgement,
                snapshot = owner.snapshot(),
                expectedServiceStartGeneration = session.serviceStartGeneration,
            ),
        )
        assertFalse(
            shouldRunJoinedDurableRecoveryPass(
                acknowledgement = acknowledgement,
                snapshot = owner.snapshot().copy(
                    continuationPhase = AndroidVpnServiceDurableRecoveryContinuationPhase.Standby,
                ),
                expectedServiceStartGeneration = session.serviceStartGeneration + 1,
            ),
        )
    }

    @Test
    fun `one Handler token promotes and begins at most once`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(1).session
        val first = requireNotNull(owner.reserveInitialActor(session))
        val firstRunning = requireNotNull(owner.beginActor(first))
        val delayed = requireNotNull(
            owner.deferToHandler(
                firstRunning,
                AndroidVpnServiceDurableRecoveryContinuationPhase.PreAttach,
            ),
        )

        val promoted = requireNotNull(owner.promoteHandler(delayed))
        assertNull(owner.promoteHandler(delayed))
        val retryRunning = requireNotNull(owner.beginActor(promoted))
        assertNull(owner.beginActor(promoted))
        assertEquals(1, owner.settleRunning(retryRunning))
        assertNull(owner.settleRunning(retryRunning))
    }

    @Test
    fun `standby transition permanently fences the old pre-attach lease`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(7).session
        val preAttach = requireNotNull(
            owner.beginActor(requireNotNull(owner.reserveInitialActor(session))),
        )
        val standby = requireNotNull(
            owner.continueRunning(
                preAttach,
                AndroidVpnServiceDurableRecoveryContinuationPhase.Standby,
            ),
        )

        assertFalse(owner.isRunning(preAttach))
        assertNull(owner.settleRunning(preAttach))
        assertTrue(owner.isRunning(standby))
        assertEquals(7, owner.settleRunning(standby))
    }

    @Test
    fun `unexpected actor throwable settles only its exact running lease`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(17).session
        val running = requireNotNull(
            owner.beginActor(requireNotNull(owner.reserveInitialActor(session))),
        )
        val expected = IllegalStateException("injected actor failure")
        var settledStartId: Int? = null
        var settledLease: AndroidVpnServiceDurableRecoveryRunningLease? = null
        var observedFailure: Throwable? = null
        var containedReports = 0

        val completed = guardDurableRecoveryRunningLease(
            runningLease = running,
            stage = "test actor continuation",
            failIfStillRunning = { exactLease, failure ->
                settledLease = exactLease
                observedFailure = failure
                owner.settleRunning(exactLease)?.also { settledStartId = it } != null
            },
            reportContainedFailure = { containedReports += 1 },
        ) {
            throw expected
        }

        assertFalse(completed)
        assertSame(running, settledLease)
        assertSame(expected, observedFailure)
        assertEquals(17, settledStartId)
        assertEquals(0, containedReports)
        assertFalse(owner.isCurrent(session))
        assertFalse(owner.isRunning(running))
        assertNull(owner.snapshot().serviceStartGeneration)
        assertNull(owner.snapshot().continuationState)
        assertNull(owner.snapshot().continuationPhase)
        assertNull(owner.settleRunning(running))
    }

    @Test
    fun `old running guard cannot abort a same-session Handler successor`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(21).session
        val running = requireNotNull(
            owner.beginActor(requireNotNull(owner.reserveInitialActor(session))),
        )
        val expected = IllegalStateException("injected after Handler handoff")
        lateinit var successor: AndroidVpnServiceDurableRecoveryHandlerToken
        var exactSettlements = 0
        val contained = mutableListOf<Throwable>()

        val completed = guardDurableRecoveryRunningLease(
            runningLease = running,
            stage = "test Handler handoff",
            failIfStillRunning = { exactLease, _ ->
                owner.settleRunning(exactLease)?.let {
                    exactSettlements += 1
                    true
                } ?: false
            },
            reportContainedFailure = contained::add,
        ) {
            successor = requireNotNull(
                owner.deferToHandler(
                    running,
                    AndroidVpnServiceDurableRecoveryContinuationPhase.Standby,
                ),
            )
            throw expected
        }

        assertFalse(completed)
        assertEquals(0, exactSettlements)
        assertEquals(listOf(expected), contained)
        assertTrue(owner.isCurrent(session))
        assertEquals(
            AndroidVpnServiceDurableRecoveryContinuationState.HandlerPending,
            owner.snapshot().continuationState,
        )
        assertEquals(
            AndroidVpnServiceDurableRecoveryContinuationPhase.Standby,
            owner.snapshot().continuationPhase,
        )
        assertEquals(2L, owner.snapshot().continuationSequence)
        assertNull(owner.settleRunning(running))
        assertEquals(21, owner.abortPending(successor))
        assertFalse(owner.isCurrent(session))
    }

    @Test
    fun `normal actor return without handoff fails the running lease invariant`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(31).session
        val running = requireNotNull(
            owner.beginActor(requireNotNull(owner.reserveInitialActor(session))),
        )
        var observedFailure: Throwable? = null
        var settlements = 0

        val completed = guardDurableRecoveryRunningLease(
            runningLease = running,
            stage = "test normal return",
            failIfStillRunning = { exactLease, failure ->
                observedFailure = failure
                owner.settleRunning(exactLease)?.let {
                    settlements += 1
                    true
                } ?: false
            },
            action = {},
        )

        assertFalse(completed)
        assertEquals(1, settlements)
        assertTrue(observedFailure is IllegalStateException)
        assertTrue(
            observedFailure?.message.orEmpty().contains(
                "returned without settling or transferring its exact running lease",
            ),
        )
        assertFalse(owner.isCurrent(session))
        assertNull(owner.snapshot().continuationState)
    }

    @Test
    fun `nested standby guard settles the exact successor after continueRunning`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(41).session
        owner.admitOrJoin(42)
        val preAttach = requireNotNull(
            owner.beginActor(requireNotNull(owner.reserveInitialActor(session))),
        )
        val expected = IllegalStateException("injected standby handoff failure")
        val settledLeases = mutableListOf<AndroidVpnServiceDurableRecoveryRunningLease>()
        val settledStartIds = mutableListOf<Int>()
        val observedFailures = mutableListOf<Throwable>()
        val contained = mutableListOf<Throwable>()
        lateinit var standby: AndroidVpnServiceDurableRecoveryRunningLease
        fun settleExact(
            lease: AndroidVpnServiceDurableRecoveryRunningLease,
            failure: Throwable,
        ): Boolean {
            val startId = owner.settleRunning(lease) ?: return false
            settledLeases += lease
            settledStartIds += startId
            observedFailures += failure
            return true
        }

        val outerCompleted = guardDurableRecoveryRunningLease(
            runningLease = preAttach,
            stage = "test pre-attach handoff",
            failIfStillRunning = ::settleExact,
            reportContainedFailure = contained::add,
        ) {
            standby = requireNotNull(
                owner.continueRunning(
                    preAttach,
                    AndroidVpnServiceDurableRecoveryContinuationPhase.Standby,
                ),
            )
            assertFalse(
                guardDurableRecoveryRunningLease(
                    runningLease = standby,
                    stage = "test nested standby",
                    failIfStillRunning = ::settleExact,
                    reportContainedFailure = contained::add,
                ) {
                    throw expected
                },
            )
        }

        assertTrue(outerCompleted)
        assertEquals(listOf(standby), settledLeases)
        assertEquals(listOf(42), settledStartIds)
        assertEquals(1, observedFailures.size)
        assertSame(expected, observedFailures.single())
        assertTrue(contained.isEmpty())
        assertFalse(owner.isCurrent(session))
        assertFalse(owner.isRunning(preAttach))
        assertFalse(owner.isRunning(standby))
        assertNull(owner.snapshot().continuationState)
    }

    @Test
    fun `running guard contains a finalizer failure after exact settlement`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(51).session
        val running = requireNotNull(
            owner.beginActor(requireNotNull(owner.reserveInitialActor(session))),
        )
        val actionFailure = IllegalStateException("injected actor failure")
        val finalizerFailure = IllegalArgumentException("injected finalizer failure")
        val contained = mutableListOf<Throwable>()

        assertFalse(
            guardDurableRecoveryRunningLease(
                runningLease = running,
                stage = "test failing finalizer",
                failIfStillRunning = { exactLease, _ ->
                    assertEquals(51, owner.settleRunning(exactLease))
                    throw finalizerFailure
                },
                reportContainedFailure = contained::add,
            ) {
                throw actionFailure
            },
        )

        assertEquals(1, contained.size)
        assertSame(actionFailure, contained.single())
        assertEquals(listOf(finalizerFailure), actionFailure.suppressed.toList())
        assertFalse(owner.isCurrent(session))
        assertFalse(owner.isRunning(running))
        assertNull(owner.snapshot().continuationState)
    }

    @Test
    fun `supersede before actor begin invalidates the token without acknowledgement`() {
        val owner = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val session = owner.admitOrJoin(9, 41).session
        val pending = requireNotNull(owner.reserveInitialActor(session))
        var acknowledgements = 0

        owner.supersedeForDispatch()

        assertNull(owner.beginActor(pending))
        assertEquals(
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Stale,
            owner.acknowledgeJoined(session) {
                acknowledgements += 1
                AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(it)
            },
        )
        assertEquals(0, acknowledgements)
    }

    @Test
    fun `owner-free Service remains alive until every native obligation is terminal`() {
        assertEquals(
            AndroidVpnServicePostNativeResultDisposition.KeepActiveOwner,
            durableServicePostNativeResultDisposition(
                AndroidVpnServiceDurableOwnerObservation.Active(TEST_OWNER),
                emptyList(),
            ),
        )
        assertEquals(
            AndroidVpnServicePostNativeResultDisposition.KeepNativeOperationInFlight,
            durableServicePostNativeResultDisposition(
                AndroidVpnServiceDurableOwnerObservation.OperationInFlight,
                listOf(
                    AndroidVpnServiceDurableRecoveryNativeObligation(
                        AndroidHostCommandEffectState.Claimed,
                        9_000,
                    ),
                ),
            ),
        )
        assertEquals(
            AndroidVpnServicePostNativeResultDisposition.FailInFlightWithoutClaimedObligation,
            durableServicePostNativeResultDisposition(
                AndroidVpnServiceDurableOwnerObservation.OperationInFlight,
                listOf(
                    AndroidVpnServiceDurableRecoveryNativeObligation(
                        AndroidHostCommandEffectState.Ready,
                        null,
                    ),
                ),
            ),
        )
        listOf(
            emptyList(),
            listOf(
                AndroidVpnServiceDurableRecoveryNativeObligation(
                    AndroidHostCommandEffectState.Unknown,
                    null,
                ),
            ),
        ).forEach { obligations ->
            assertEquals(
                AndroidVpnServicePostNativeResultDisposition.FailInFlightWithoutClaimedObligation,
                durableServicePostNativeResultDisposition(
                    AndroidVpnServiceDurableOwnerObservation.OperationInFlight,
                    obligations,
                ),
            )
        }
        assertEquals(
            AndroidVpnServicePostNativeResultDisposition.KeepNonterminalNativeObligation,
            durableServicePostNativeResultDisposition(
                AndroidVpnServiceDurableOwnerObservation.Empty,
                listOf(
                    AndroidVpnServiceDurableRecoveryNativeObligation(
                        AndroidHostCommandEffectState.Ready,
                        null,
                    ),
                ),
            ),
        )
        assertEquals(
            AndroidVpnServicePostNativeResultDisposition.FinalizeOwnerFree,
            durableServicePostNativeResultDisposition(
                AndroidVpnServiceDurableOwnerObservation.Empty,
                emptyList(),
            ),
        )
        assertEquals(
            AndroidVpnServicePostNativeResultDisposition.FailUnobservable,
            durableServicePostNativeResultDisposition(
                AndroidVpnServiceDurableOwnerObservation.Unobservable(
                    IllegalStateException("injected owner read failure"),
                ),
                emptyList(),
            ),
        )
    }

    @Test
    fun `post-native observation rebases an in-flight terminal race onto the stable owner`() {
        val authorityVersions = listOf(1, 2, 2, 2).iterator()
        val owners = listOf(
            AndroidVpnServiceDurableOwnerObservation.OperationInFlight,
            AndroidVpnServiceDurableOwnerObservation.Active(TEST_OWNER),
        ).iterator()

        val stable = observeStableDurableServicePostNativeState(
            snapshotAuthority = { authorityVersions.next() },
            authorityVersion = { it },
            snapshotOwner = { owners.next() },
        )

        assertEquals(2, stable.authority)
        assertEquals(AndroidVpnServiceDurableOwnerObservation.Active(TEST_OWNER), stable.owner)
    }

    @Test
    fun `post-native observation fails closed after bounded Authority churn`() {
        var version = 0

        assertThrows(IllegalStateException::class.java) {
            observeStableDurableServicePostNativeState(
                snapshotAuthority = { ++version },
                authorityVersion = { it },
                snapshotOwner = { AndroidVpnServiceDurableOwnerObservation.OperationInFlight },
                maxRebases = 1,
            )
        }
    }

    @Test
    fun `newer durable admission invalidates an old recovery failure continuation`() {
        val fence = AndroidVpnServiceDurableStartGenerationFence()
        val oldRecovery = fence.admit()
        val newerStart = fence.admit()
        var retirements = 0

        if (fence.isCurrent(oldRecovery)) retirements += 1

        assertEquals(0, retirements)
        assertFalse(fence.isCurrent(oldRecovery))
        assertTrue(fence.isCurrent(newerStart))
    }

    @Test
    fun `same exact Service ownership is replayable while another generation is a winner`() {
        val epoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"1".repeat(64)}")
        val currentIdentity = AndroidPlatformNativeRuntimeServiceIdentity(epoch, 7)
        fun runtime(
            generation: Long,
            lifecycle: AndroidPlatformNativeRuntimeDurableLifecycle,
        ) = AndroidPlatformNativeRuntimeDurableState(
            processEpoch = epoch,
            processStartedUnixMs = 1,
            serviceGeneration = generation,
            lifecycle = lifecycle,
            resourceRevision = 2,
            activeReceiptKey = null,
            observedOwner = null,
            updatedUnixMs = 2,
            externalWitnessID = "test-runtime:$generation",
            detail = null,
        )

        assertEquals(
            AndroidVpnServiceDurablePreAttachRuntimeObservation.OwnedByCurrentService,
            observeDurablePreAttachRuntime(
                runtime(7, AndroidPlatformNativeRuntimeDurableLifecycle.Attached),
                epoch,
                currentIdentity,
            ),
        )
        assertEquals(
            AndroidVpnServiceDurablePreAttachRuntimeObservation.OwnedByCurrentService,
            observeDurablePreAttachRuntime(
                runtime(7, AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady),
                epoch,
                currentIdentity,
            ),
        )
        assertEquals(
            AndroidVpnServiceDurablePreAttachRuntimeObservation.ConcurrentOwner,
            observeDurablePreAttachRuntime(
                runtime(8, AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady),
                epoch,
                currentIdentity,
            ),
        )
        val blockedSynthesis = AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached,
        )
        assertTrue(
            durableRecoveryPreAttachDecision(
                blockedSynthesis,
                AndroidVpnServiceDurablePreAttachRuntimeObservation.OwnedByCurrentService,
                nowElapsedMs = 10,
                deadlineElapsedMs = 100,
                pollIntervalMs = 10,
            ) is AndroidVpnServiceDurablePreAttachDecision.Complete,
        )
        assertTrue(
            durableRecoveryPreAttachDecision(
                blockedSynthesis,
                AndroidVpnServiceDurablePreAttachRuntimeObservation.ConcurrentOwner,
                nowElapsedMs = 10,
                deadlineElapsedMs = 100,
                pollIntervalMs = 10,
            ) is AndroidVpnServiceDurablePreAttachDecision.FailInconsistentOwner,
        )
    }

    @Test
    fun `pre-attach proof read failure invokes fail closed and returns no observation`() {
        val epoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"2".repeat(64)}")
        val failure = IllegalStateException("injected proof read failure")
        val failures = mutableListOf<Throwable>()

        val observation = observeDurablePreAttachRuntimeFailClosed(
            readRuntime = { throw failure },
            expectedProcessEpoch = epoch,
            currentServiceIdentity = AndroidPlatformNativeRuntimeServiceIdentity(epoch, 1),
            failClosed = { failures += it },
        )

        assertEquals(null, observation)
        assertEquals(listOf(failure), failures)
    }

    @Test
    fun `two phase recovery synthesizes before attach foreground and Ready scan`() {
        val events = mutableListOf<String>()
        val coordinator = AndroidVpnServiceDurableRecoveryPhaseCoordinator(
            synthesizeIdleRestore = {
                events += "synth"
                "no-op"
            },
            attachLedger = {
                events += "attach"
                "ledger"
            },
            publishForeground = { attachment ->
                assertEquals("ledger", attachment)
                events += "foreground"
            },
            scanReadyAndReconcile = {
                events += "scan"
                "recovered"
            },
        )

        val result = coordinator.recover()

        assertEquals(listOf("synth", "attach", "foreground", "scan"), events)
        assertEquals("no-op", result.synthesis)
        assertEquals("recovered", result.recovery)
    }

    @Test
    fun `synthesis failure releases no ledger foreground or Ready scan`() {
        val events = mutableListOf<String>()
        val failure = IllegalStateException("injected idle restore synthesis failure")
        val coordinator = AndroidVpnServiceDurableRecoveryPhaseCoordinator(
            synthesizeIdleRestore = {
                events += "synth"
                throw failure
            },
            attachLedger = {
                events += "attach"
                Unit
            },
            publishForeground = { events += "foreground" },
            scanReadyAndReconcile = {
                events += "scan"
                Unit
            },
        )

        val observed = runCatching { coordinator.recover() }.exceptionOrNull()

        assertSame(failure, observed)
        assertEquals(listOf("synth"), events)
    }

    @Test
    fun `retirement after foreground fences Ready scan`() {
        val events = mutableListOf<String>()
        var currentAttempt = true
        val coordinator = AndroidVpnServiceDurableRecoveryPhaseCoordinator(
            synthesizeIdleRestore = {
                events += "synth"
                Unit
            },
            attachLedger = {
                events += "attach"
                Unit
            },
            publishForeground = {
                events += "foreground"
                currentAttempt = false
            },
            scanReadyAndReconcile = { events += "scan" },
            requireCurrentAttempt = {
                check(currentAttempt) { "retired recovery attempt" }
            },
        )

        val failure = runCatching { coordinator.recover() }.exceptionOrNull()

        assertEquals("retired recovery attempt", failure?.message)
        assertEquals(listOf("synth", "attach", "foreground"), events)
    }

    @Test
    fun `same recovery waits for Retired cleanup then synthesizes before attach`() {
        val events = mutableListOf<String>()
        val blockedSynthesis = AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached,
        )
        val retired = durableRecoveryPreAttachDecision(
            synthesis = blockedSynthesis,
            observation =
                AndroidVpnServiceDurablePreAttachRuntimeObservation.RetiredCleanupPending,
            nowElapsedMs = 0,
            deadlineElapsedMs = 1_000,
            pollIntervalMs = 100,
        )
        events += "retry:${(retired as AndroidVpnServiceDurablePreAttachDecision.Retry).delayMs}"
        val detached = durableRecoveryPreAttachDecision(
            synthesis = blockedSynthesis,
            observation = AndroidVpnServiceDurablePreAttachRuntimeObservation.Detached,
            nowElapsedMs = 100,
            deadlineElapsedMs = 1_000,
            pollIntervalMs = 100,
        )
        events += "retry:${(detached as AndroidVpnServiceDurablePreAttachDecision.Retry).delayMs}"
        val completedSynthesis = AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.TunnelNotActive,
        )
        val completed = durableRecoveryPreAttachDecision(
            synthesis = completedSynthesis,
            observation = AndroidVpnServiceDurablePreAttachRuntimeObservation.Detached,
            nowElapsedMs = 100,
            deadlineElapsedMs = 1_000,
            pollIntervalMs = 100,
        ) as AndroidVpnServiceDurablePreAttachDecision.Complete
        val phases = AndroidVpnServiceDurableRecoveryPhaseCoordinator(
            synthesizeIdleRestore = {
                events += "synth-complete"
                completed.synthesis
            },
            attachLedger = { events += "attach" },
            publishForeground = { events += "foreground" },
            scanReadyAndReconcile = { events += "scan" },
        )

        phases.recover()

        assertEquals(
            listOf(
                "retry:100",
                "retry:0",
                "synth-complete",
                "attach",
                "foreground",
                "scan",
            ),
            events,
        )
    }

    @Test
    fun `Retired cleanup timeout releases no attach foreground or Ready scan`() {
        val decision = durableRecoveryPreAttachDecision(
            synthesis = AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp(
                AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached,
            ),
            observation =
                AndroidVpnServiceDurablePreAttachRuntimeObservation.RetiredCleanupPending,
            nowElapsedMs = 250,
            deadlineElapsedMs = 250,
            pollIntervalMs = 100,
        )

        assertTrue(decision is AndroidVpnServiceDurablePreAttachDecision.Fail)
        assertTrue((decision as AndroidVpnServiceDurablePreAttachDecision.Fail).detail.contains("timed out"))
    }

    @Test
    fun `inconsistent concurrent owner fails closed without attachment`() {
        val decision = durableRecoveryPreAttachDecision(
            synthesis = AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp(
                AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached,
            ),
            observation = AndroidVpnServiceDurablePreAttachRuntimeObservation.ConcurrentOwner,
            nowElapsedMs = 0,
            deadlineElapsedMs = 1_000,
            pollIntervalMs = 100,
        )

        assertTrue(
            decision is AndroidVpnServiceDurablePreAttachDecision.FailInconsistentOwner,
        )
    }

    @Test
    fun `owner free checkpoint waits for both retirement and physical cleanup then wakes`() {
        val events = mutableListOf<String>()
        val coordinator = AndroidVpnServiceDurableRetirementCompletionCoordinator(
            confirmOwnerFreeCheckpoint = { events += "checkpoint" },
            armImmediateRecovery = { events += "wake" },
        )

        coordinator.recordPhysicalAbandonProven()
        assertEquals(emptyList<String>(), events)
        assertFalse(coordinator.snapshot().checkpointStarted)

        coordinator.recordLedgerRetired()
        coordinator.recordLedgerRetired()
        coordinator.recordPhysicalAbandonProven()
        assertEquals(
            AndroidVpnServiceDurableCheckpointAttempt.Completed,
            coordinator.attemptCheckpointIfReady(),
        )

        assertEquals(listOf("checkpoint", "wake"), events)
        assertTrue(coordinator.snapshot().checkpointConfirmed)
        assertTrue(coordinator.snapshot().wakeArmed)
    }

    @Test
    fun `checkpoint failure arms no recovery wake`() {
        val failure = IllegalStateException("injected owner-free checkpoint failure")
        val failures = mutableListOf<Throwable>()
        var wakeAttempts = 0
        val coordinator = AndroidVpnServiceDurableRetirementCompletionCoordinator(
            confirmOwnerFreeCheckpoint = { throw failure },
            armImmediateRecovery = { wakeAttempts += 1 },
            reportCheckpointFailure = { failures += it },
        )

        coordinator.recordLedgerRetired()
        coordinator.recordPhysicalAbandonProven()
        val first = coordinator.attemptCheckpointIfReady()
        val second = coordinator.attemptCheckpointIfReady()
        val third = coordinator.attemptCheckpointIfReady()

        assertTrue(first is AndroidVpnServiceDurableCheckpointAttempt.RetryableFailure)
        assertTrue(second is AndroidVpnServiceDurableCheckpointAttempt.RetryableFailure)
        assertTrue(third is AndroidVpnServiceDurableCheckpointAttempt.FailedPermanent)
        assertEquals(listOf(failure), failures)
        assertEquals(0, wakeAttempts)
        assertFalse(coordinator.snapshot().checkpointConfirmed)
        assertFalse(coordinator.snapshot().wakeAttempted)
        assertFalse(coordinator.snapshot().checkpointStarted)
    }

    @Test
    fun `failed checkpoint retry succeeds and arms recovery wake`() {
        var checkpointAttempts = 0
        var wakes = 0
        val coordinator = AndroidVpnServiceDurableRetirementCompletionCoordinator(
            confirmOwnerFreeCheckpoint = {
                checkpointAttempts += 1
                if (checkpointAttempts == 1) {
                    throw IllegalStateException("injected first checkpoint failure")
                }
            },
            armImmediateRecovery = { wakes += 1 },
            maxCheckpointAttempts = 3,
        )

        coordinator.recordLedgerRetired()
        coordinator.recordPhysicalAbandonProven()
        assertTrue(
            coordinator.attemptCheckpointIfReady() is
                AndroidVpnServiceDurableCheckpointAttempt.RetryableFailure,
        )
        assertEquals(1, checkpointAttempts)
        assertFalse(coordinator.snapshot().checkpointStarted)
        assertEquals(
            AndroidVpnServiceDurableCheckpointAttempt.Completed,
            coordinator.attemptCheckpointIfReady(),
        )

        assertEquals(2, checkpointAttempts)
        assertEquals(1, wakes)
        assertTrue(coordinator.snapshot().checkpointConfirmed)
        assertTrue(coordinator.snapshot().wakeArmed)
    }

    @Test
    fun `superseded ledger completes predecessor cleanup without stale checkpoint or wake`() {
        var checkpoints = 0
        var wakes = 0
        val coordinator = AndroidVpnServiceDurableRetirementCompletionCoordinator(
            confirmOwnerFreeCheckpoint = { checkpoints += 1 },
            armImmediateRecovery = { wakes += 1 },
        )

        coordinator.recordLedgerSuperseded()
        coordinator.recordPhysicalAbandonProven()

        assertEquals(
            AndroidVpnServiceDurableCheckpointAttempt.Completed,
            coordinator.attemptCheckpointIfReady(),
        )
        assertEquals(0, checkpoints)
        assertEquals(0, wakes)
        assertTrue(coordinator.snapshot().ledgerSuperseded)
        assertFalse(coordinator.snapshot().checkpointConfirmed)
    }

    @Test
    fun `concurrent cleanup records share one checkpoint in flight`() {
        val enteredCheckpoint = CountDownLatch(1)
        val releaseCheckpoint = CountDownLatch(1)
        val attempts = AtomicInteger()
        val wakes = AtomicInteger()
        val coordinator = AndroidVpnServiceDurableRetirementCompletionCoordinator(
            confirmOwnerFreeCheckpoint = {
                attempts.incrementAndGet()
                enteredCheckpoint.countDown()
                assertTrue(releaseCheckpoint.await(5, TimeUnit.SECONDS))
            },
            armImmediateRecovery = { wakes.incrementAndGet() },
        )
        coordinator.recordLedgerRetired()
        coordinator.recordPhysicalAbandonProven()
        val first = Thread { coordinator.attemptCheckpointIfReady() }
        first.start()
        assertTrue(enteredCheckpoint.await(5, TimeUnit.SECONDS))

        val duplicateResult = AtomicReference<AndroidVpnServiceDurableCheckpointAttempt>()
        val duplicate = Thread {
            coordinator.recordLedgerRetired()
            coordinator.recordPhysicalAbandonProven()
            duplicateResult.set(coordinator.attemptCheckpointIfReady())
        }
        duplicate.start()
        duplicate.join(5_000)

        assertEquals(1, attempts.get())
        assertTrue(coordinator.snapshot().checkpointStarted)
        assertTrue(
            duplicateResult.get() is AndroidVpnServiceDurableCheckpointAttempt.RetryableFailure,
        )
        releaseCheckpoint.countDown()
        first.join(5_000)

        assertEquals(1, attempts.get())
        assertEquals(1, wakes.get())
        assertTrue(coordinator.snapshot().checkpointConfirmed)
    }

    @Test
    fun `wake failure never rolls back confirmed owner free checkpoint`() {
        val failure = IllegalStateException("injected immediate wake failure")
        val failures = mutableListOf<Throwable>()
        var checkpoints = 0
        val coordinator = AndroidVpnServiceDurableRetirementCompletionCoordinator(
            confirmOwnerFreeCheckpoint = { checkpoints += 1 },
            armImmediateRecovery = { throw failure },
            reportWakeFailure = { failures += it },
        )

        coordinator.recordLedgerRetired()
        coordinator.recordPhysicalAbandonProven()
        assertEquals(
            AndroidVpnServiceDurableCheckpointAttempt.Completed,
            coordinator.attemptCheckpointIfReady(),
        )

        assertEquals(1, checkpoints)
        assertEquals(listOf(failure), failures)
        assertTrue(coordinator.snapshot().checkpointConfirmed)
        assertTrue(coordinator.snapshot().wakeAttempted)
        assertFalse(coordinator.snapshot().wakeArmed)
    }

    @Test
    fun `successful physical abandon does not poison the native worker`() {
        var abandoned = 0
        val restartReasons = mutableListOf<String>()
        val failures = mutableListOf<Throwable>()

        abandonDurablePhysicalOwnerWithRestartFence(
            abandon = { abandoned += 1 },
            markRestartRequired = { reason -> restartReasons += reason },
            reportFailure = { _, failure -> failures += failure },
        )

        assertEquals(1, abandoned)
        assertTrue(restartReasons.isEmpty())
        assertTrue(failures.isEmpty())
    }

    @Test
    fun `failed physical abandon poisons process before preserving original failure`() {
        val failure = IllegalStateException("resource proof failed")
        val restartReasons = mutableListOf<String>()
        val reported = mutableListOf<Pair<String, Throwable>>()

        assertSame(
            failure,
            assertThrows(IllegalStateException::class.java) {
                abandonDurablePhysicalOwnerWithRestartFence(
                    abandon = { throw failure },
                    markRestartRequired = { reason -> restartReasons += reason },
                    reportFailure = { message, error -> reported += message to error },
                )
            },
        )

        assertEquals(1, restartReasons.size)
        assertTrue(restartReasons.single().contains("did not prove"))
        assertEquals(listOf(restartReasons.single() to failure), reported)
    }

    @Test
    fun `resource empty recovery retirement completes native cancellation barrier`() {
        val operations = Executors.newSingleThreadExecutor()
        val worker = AndroidTunnelNativeWorker(operations)
        val cleanupOwner = RecoveryCleanupOwner()
        var cancellationGeneration = 0L
        var physicalProofs = 0
        try {
            val lifecycle = AndroidVpnServiceDurableLifecycleCoordinator(
                cleanupOwner = cleanupOwner,
                cleanupKey = { recoveryDurableCleanupKey(1L) },
                revokeLogicalAuthority = {},
                poisonRuntime = { reason ->
                    cancellationGeneration = worker.cancelOutstandingOperations(reason)
                },
                shutdownCommandExecutor = {},
                physicalAbandon = {
                    routeDurablePhysicalAbandon(
                        nativeRuntimeInitialized = false,
                        resourceControllerInitialized = false,
                        abandonNativeRuntime = {
                            throw AssertionError("empty recovery initialized native runtime")
                        },
                        abandonResourceController = {
                            throw AssertionError("empty recovery initialized resource controller")
                        },
                        abandonWithoutInitializedOwner = {
                            assertTrue(worker.awaitOperationQuiescence(100))
                            assertTrue(
                                completeDurablePhysicalAbandonBarrier(
                                    nativeWorker = worker,
                                    cancellationGeneration = cancellationGeneration,
                                    resourcesReleased = { true },
                                    publishPhysicalAbandonProof = { physicalProofs += 1 },
                                ),
                            )
                        },
                    )
                },
                confirmOwnerFreeCheckpoint = {
                    AndroidVpnServiceDurableCheckpointAttempt.Completed
                },
            )

            assertTrue(lifecycle.retire("empty recovery Service completed"))
            assertFalse(worker.state().cancelling)
            cleanupOwner.runUntilTerminal()

            val state = worker.state()
            assertEquals(0, state.acceptedOperationCount)
            assertFalse(state.cancelling)
            assertFalse(state.restartRequired)
            assertEquals(1, physicalProofs)
        } finally {
            worker.shutdownNow()
        }
    }

    @Test
    fun `early admitted failure before Host capability attach retires with exact owner key`() {
        val cleanupOwner = RecoveryCleanupOwner()
        val logicalCleanup = AndroidVpnServiceDurableLogicalCleanupTracker()
        var checkpointStoreCalls = 0
        val completion = AndroidVpnServiceDurableRetirementCompletionCoordinator(
            confirmOwnerFreeCheckpoint = {
                // Production deliberately performs no Store call when no ledger was ever attached.
                if (logicalCleanup.hasLedgerAttachmentHistory()) checkpointStoreCalls += 1
            },
            armImmediateRecovery = {},
        )
        val lifecycle = AndroidVpnServiceDurableLifecycleCoordinator(
            cleanupOwner = cleanupOwner,
            cleanupKey = { recoveryDurableCleanupKey(4L) },
            revokeLogicalAuthority = {
                val ledgerWasAttached = logicalCleanup.hasLedgerAttachmentHistory()
                val attempt = logicalCleanup.attempt(
                    retireLedger = { error("pre-capability failure has no ledger") },
                    stopForeground = { error("pre-capability failure has no foreground") },
                )
                assertFalse(attempt.ledgerRetirementPending)
                assertFalse(attempt.foregroundStopPending)
                if (!ledgerWasAttached) completion.recordLedgerRetired()
            },
            poisonRuntime = {},
            shutdownCommandExecutor = {},
            physicalAbandon = completion::recordPhysicalAbandonProven,
            confirmOwnerFreeCheckpoint = completion::attemptCheckpointIfReady,
        )

        assertTrue(lifecycle.retire("Host acquisition failed before capability attach"))
        cleanupOwner.runUntilTerminal()

        assertEquals(0, checkpointStoreCalls)
        assertTrue(completion.snapshot().checkpointConfirmed)
        assertEquals(
            AndroidVpnServicePhysicalAbandonState.Succeeded,
            lifecycle.snapshot().physicalAbandonState,
        )
        assertEquals(4L, cleanupOwner.admittedKey?.serviceOwnerGeneration)
        assertEquals(
            RECOVERY_CLEANUP_EPOCH,
            cleanupOwner.admittedKey?.nativeServiceIdentity?.processEpoch,
        )
    }

    @Test
    fun `lifecycle physical abandon retry retains exact real worker cancellation generation`() {
        val worker = AndroidTunnelNativeWorker()
        val cancellationOwner = AndroidVpnServiceExactCancellationGenerationOwner(worker)
        val cleanupOwner = RecoveryCleanupOwner()
        val observedGenerations = mutableListOf<Long>()
        var abandonAttempts = 0
        var physicalProofs = 0
        try {
            val lifecycle = AndroidVpnServiceDurableLifecycleCoordinator(
                cleanupOwner = cleanupOwner,
                cleanupKey = { recoveryDurableCleanupKey(2L) },
                revokeLogicalAuthority = {},
                poisonRuntime = { reason ->
                    observedGenerations += cancellationOwner.establish(reason)
                },
                shutdownCommandExecutor = {},
                physicalAbandon = {
                    abandonAttempts += 1
                    val generation = cancellationOwner.establish("physical abandon retry")
                    observedGenerations += generation
                    if (abandonAttempts == 1) {
                        throw IllegalStateException("injected first physical abandon failure")
                    }
                    assertTrue(worker.awaitOperationQuiescence(100))
                    assertTrue(
                        completeDurablePhysicalAbandonBarrier(
                            nativeWorker = worker,
                            cancellationGeneration = generation,
                            resourcesReleased = { true },
                            publishPhysicalAbandonProof = { physicalProofs += 1 },
                        ),
                    )
                },
                confirmOwnerFreeCheckpoint = {
                    AndroidVpnServiceDurableCheckpointAttempt.Completed
                },
            )

            assertTrue(lifecycle.retire("retry exact native cleanup"))
            cleanupOwner.runUntilTerminal()

            assertEquals(listOf(1L, 1L, 1L), observedGenerations)
            assertEquals(2, abandonAttempts)
            assertEquals(1, physicalProofs)
            assertFalse(worker.state().cancelling)
            assertEquals(
                AndroidVpnServicePhysicalAbandonState.Succeeded,
                lifecycle.snapshot().physicalAbandonState,
            )
        } finally {
            worker.shutdownNow()
        }
    }

    @Test
    fun `logical cleanup failure keeps native fence closed until retry commits physical proof`() {
        val worker = AndroidTunnelNativeWorker()
        val cancellationOwner = AndroidVpnServiceExactCancellationGenerationOwner(worker)
        val cleanupOwner = RecoveryCleanupOwner()
        val failures = mutableListOf<String>()
        var revokeAttempts = 0
        var physicalProofs = 0
        try {
            val lifecycle = AndroidVpnServiceDurableLifecycleCoordinator(
                cleanupOwner = cleanupOwner,
                cleanupKey = { recoveryDurableCleanupKey(3L) },
                revokeLogicalAuthority = {
                    revokeAttempts += 1
                    if (revokeAttempts == 1) error("injected transient ledger retirement failure")
                },
                poisonRuntime = { reason -> cancellationOwner.establish(reason) },
                shutdownCommandExecutor = {},
                physicalAbandon = {
                    assertTrue(worker.awaitOperationQuiescence(100))
                    assertTrue(
                        completeDurablePhysicalAbandonBarrier(
                            nativeWorker = worker,
                            cancellationGeneration = cancellationOwner.establish("physical commit"),
                            resourcesReleased = { true },
                            publishPhysicalAbandonProof = { physicalProofs += 1 },
                        ),
                    )
                },
                confirmOwnerFreeCheckpoint = {
                    AndroidVpnServiceDurableCheckpointAttempt.Completed
                },
                reportFailure = { message, _ -> failures += message },
            )

            cancellationOwner.establish("synchronous retirement fence")
            assertTrue(lifecycle.retire("transient logical cleanup failure"))
            cleanupOwner.runUntilTerminal()

            assertEquals(AndroidVpnServicePhysicalAbandonState.Succeeded, lifecycle.snapshot().physicalAbandonState)
            assertFalse(worker.state().cancelling)
            assertFalse(worker.state().restartRequired)
            assertEquals(1, physicalProofs)
            assertEquals(1, failures.size)
            assertTrue(failures.single().contains("revoke durable Service authority attempt 1"))
        } finally {
            worker.shutdownNow()
        }
    }

    @Test
    fun `superseded cancellation generation cannot publish physical cleanup proof`() {
        val worker = AndroidTunnelNativeWorker()
        var physicalProofs = 0
        try {
            val staleGeneration = worker.cancelOutstandingOperations("retiring Service")
            worker.cancelOutstandingOperations("newer cancellation barrier")

            assertFalse(
                completeDurablePhysicalAbandonBarrier(
                    nativeWorker = worker,
                    cancellationGeneration = staleGeneration,
                    resourcesReleased = { true },
                    publishPhysicalAbandonProof = { physicalProofs += 1 },
                ),
            )

            assertEquals(0, physicalProofs)
            assertTrue(worker.state().cancelling)
            assertFalse(
                durablePhysicalAbandonFailureRequiresProcessRestart(worker.state()),
            )
        } finally {
            worker.shutdownNow()
        }
    }

    @Test
    fun `failed pre-release resource observation retains exact cancellation fence for retry`() {
        val worker = AndroidTunnelNativeWorker()
        var physicalProofs = 0
        var resourceChecks = 0
        try {
            val generation = worker.cancelOutstandingOperations("retiring Service")

            assertFalse(
                completeDurablePhysicalAbandonBarrier(
                    nativeWorker = worker,
                    cancellationGeneration = generation,
                    resourcesReleased = {
                        resourceChecks += 1
                        false
                    },
                    publishPhysicalAbandonProof = { physicalProofs += 1 },
                ),
            )

            assertEquals(1, resourceChecks)
            assertEquals(0, physicalProofs)
            assertTrue(worker.state().cancelling)
            assertFalse(worker.state().restartRequired)
            assertFalse(
                durablePhysicalAbandonFailureRequiresProcessRestart(worker.state()),
            )
        } finally {
            worker.shutdownNow()
        }
    }

    @Test
    fun `resource regression after exact barrier opens requires process restart`() {
        val worker = AndroidTunnelNativeWorker()
        var physicalProofs = 0
        var resourceChecks = 0
        try {
            val generation = worker.cancelOutstandingOperations("retiring Service")

            assertFalse(
                completeDurablePhysicalAbandonBarrier(
                    nativeWorker = worker,
                    cancellationGeneration = generation,
                    resourcesReleased = {
                        resourceChecks += 1
                        resourceChecks == 1
                    },
                    publishPhysicalAbandonProof = { physicalProofs += 1 },
                ),
            )

            assertEquals(2, resourceChecks)
            assertEquals(0, physicalProofs)
            assertFalse(worker.state().cancelling)
            assertTrue(
                durablePhysicalAbandonFailureRequiresProcessRestart(worker.state()),
            )
        } finally {
            worker.shutdownNow()
        }
    }

    @Test
    fun `restart required worker cannot publish physical cleanup proof`() {
        val worker = AndroidTunnelNativeWorker()
        var physicalProofs = 0
        try {
            val generation = worker.cancelOutstandingOperations("retiring Service")
            worker.markRestartRequired("injected unresolved native resource")

            assertFalse(
                completeDurablePhysicalAbandonBarrier(
                    nativeWorker = worker,
                    cancellationGeneration = generation,
                    resourcesReleased = { true },
                    publishPhysicalAbandonProof = { physicalProofs += 1 },
                ),
            )

            assertEquals(0, physicalProofs)
            assertTrue(worker.state().restartRequired)
            assertTrue(worker.state().cancelling)
            assertTrue(
                durablePhysicalAbandonFailureRequiresProcessRestart(worker.state()),
            )
        } finally {
            worker.shutdownNow()
        }
    }

    @Test
    fun `evaluation exception invokes fail closed exactly once`() {
        val failure = IllegalStateException("injected recovery mapping failure")
        var failClosedCalls = 0

        val completed = runDurableRecoveryEvaluationFailClosed(
            evaluation = { throw failure },
            failClosed = { observed ->
                failClosedCalls += 1
                assertSame(failure, observed)
            },
        )

        assertFalse(completed)
        assertEquals(1, failClosedCalls)
    }

    @Test
    fun `successful evaluation does not invoke fail closed`() {
        var evaluations = 0

        val completed = runDurableRecoveryEvaluationFailClosed(
            evaluation = { evaluations += 1 },
            failClosed = { throw AssertionError("successful recovery must not fail closed") },
        )

        assertTrue(completed)
        assertEquals(1, evaluations)
    }

    @Test
    fun `failed ledger and foreground cleanup remain pending until onDestroy retry succeeds`() {
        val cleanup = AndroidVpnServiceDurableLogicalCleanupTracker()
        cleanup.markLedgerAttached()
        cleanup.markForegroundStarted()
        var ledgerAttempts = 0
        var foregroundAttempts = 0

        val first = cleanup.attempt(
            retireLedger = {
                ledgerAttempts += 1
                throw IllegalStateException("injected ledger retirement failure")
            },
            stopForeground = {
                foregroundAttempts += 1
                false
            },
        )

        assertTrue(first.ledgerRetirementPending)
        assertTrue(first.foregroundStopPending)
        assertEquals(2, first.failures.size)
        assertEquals(1, ledgerAttempts)
        assertEquals(1, foregroundAttempts)

        val compensated = cleanup.attempt(
            retireLedger = { ledgerAttempts += 1 },
            stopForeground = {
                foregroundAttempts += 1
                true
            },
        )

        assertFalse(compensated.ledgerRetirementPending)
        assertFalse(compensated.foregroundStopPending)
        assertTrue(compensated.failures.isEmpty())
        assertEquals(2, ledgerAttempts)
        assertEquals(2, foregroundAttempts)
    }

    @Test
    fun `cleanup retry invokes only work which remains pending`() {
        val cleanup = AndroidVpnServiceDurableLogicalCleanupTracker()
        cleanup.markForegroundStarted()
        var foregroundAttempts = 0

        val completed = cleanup.attempt(
            retireLedger = { throw AssertionError("no ledger was attached") },
            stopForeground = {
                foregroundAttempts += 1
                true
            },
        )
        val replay = cleanup.attempt(
            retireLedger = { throw AssertionError("completed cleanup must not replay ledger") },
            stopForeground = {
                throw AssertionError("completed cleanup must not replay foreground")
            },
        )

        assertFalse(completed.ledgerRetirementPending)
        assertFalse(completed.foregroundStopPending)
        assertTrue(replay.failures.isEmpty())
        assertEquals(1, foregroundAttempts)
    }

    @Test
    fun `unadmitted provisional foreground cleanup is isolated and idempotent`() {
        val cleanup = AndroidVpnServiceDurableLogicalCleanupTracker()
        assertFalse(cleanup.hasForegroundStart())
        cleanup.markForegroundStarted()
        assertTrue(cleanup.hasForegroundStart())
        var foregroundAttempts = 0

        assertNull(
            cleanup.attemptForegroundStop {
                foregroundAttempts += 1
                true
            },
        )
        assertNull(
            cleanup.attemptForegroundStop {
                throw AssertionError("completed provisional cleanup must not replay")
            },
        )
        assertFalse(cleanup.hasForegroundStart())
        val replay = cleanup.attempt(
            retireLedger = { throw AssertionError("unadmitted start has no ledger") },
            stopForeground = { throw AssertionError("foreground was already consumed") },
        )

        assertTrue(replay.failures.isEmpty())
        assertFalse(replay.ledgerRetirementPending)
        assertFalse(replay.foregroundStopPending)
        assertEquals(1, foregroundAttempts)
    }

    @Test
    fun `failed provisional foreground cleanup remains compensatable`() {
        val cleanup = AndroidVpnServiceDurableLogicalCleanupTracker()
        cleanup.markForegroundStarted()

        assertNotNull(cleanup.attemptForegroundStop { false })
        assertTrue(cleanup.hasForegroundStart())
        val compensated = cleanup.attempt(
            retireLedger = { throw AssertionError("unadmitted start has no ledger") },
            stopForeground = { true },
        )

        assertTrue(compensated.failures.isEmpty())
        assertFalse(compensated.foregroundStopPending)
        assertFalse(cleanup.hasForegroundStart())
    }

    @Test
    fun `cleanup side effect keeps tracker observable and linearizes a newer foreground generation`() {
        val cleanup = AndroidVpnServiceDurableLogicalCleanupTracker()
        cleanup.markForegroundStarted()
        val stopEntered = CountDownLatch(1)
        val releaseStop = CountDownLatch(1)
        val executor = Executors.newFixedThreadPool(2)
        try {
            val first = executor.submit<Throwable?> {
                cleanup.attemptForegroundStop {
                    stopEntered.countDown()
                    releaseStop.await(1, TimeUnit.SECONDS)
                    true
                }
            }
            assertTrue(stopEntered.await(1, TimeUnit.SECONDS))

            assertTrue(cleanup.hasForegroundStart())
            val nextGeneration = executor.submit<Long> { cleanup.markForegroundStarted() }
            assertFalse(nextGeneration.isDone)
            releaseStop.countDown()
            assertNull(first.get(1, TimeUnit.SECONDS))
            assertEquals(2L, nextGeneration.get(1, TimeUnit.SECONDS))
            assertTrue(cleanup.hasForegroundStart())

            assertNull(cleanup.attemptForegroundStop { true })
            assertFalse(cleanup.hasForegroundStart())
        } finally {
            releaseStop.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `bounded logical cleanup retry completes transient ledger and foreground failures`() {
        val cleanup = AndroidVpnServiceDurableLogicalCleanupTracker()
        cleanup.markLedgerAttached()
        cleanup.markForegroundStarted()
        var ledgerAttempts = 0
        var foregroundAttempts = 0
        var retryWaits = 0

        val completed = retryDurableLogicalCleanup(
            maxAttempts = 3,
            beforeRetry = { retryWaits += 1 },
            attempt = {
                cleanup.attempt(
                    retireLedger = {
                        ledgerAttempts += 1
                        if (ledgerAttempts == 1) error("transient ledger failure")
                    },
                    stopForeground = {
                        foregroundAttempts += 1
                        foregroundAttempts > 1
                    },
                )
            },
        )

        assertFalse(completed.ledgerRetirementPending)
        assertFalse(completed.foregroundStopPending)
        assertTrue(completed.failures.isEmpty())
        assertEquals(2, ledgerAttempts)
        assertEquals(2, foregroundAttempts)
        assertEquals(1, retryWaits)
    }

    private class RecoveryCleanupOwner : AndroidVpnServiceCleanupProcessOwnerPort {
        override val processEpoch = RECOVERY_CLEANUP_EPOCH
        private val ticket = AndroidVpnServiceCleanupTaskTicket(1L, 1L)
        var admittedKey: AndroidVpnServiceCleanupKey.DurableRetirement? = null
            private set
        private var attempt:
            ((AndroidVpnServiceCleanupAttemptContext) -> AndroidVpnServiceCleanupAttemptResult)? =
            null
        private var observer: ((AndroidVpnServiceCleanupTerminal) -> Unit)? = null
        private var attemptID = 0L
        private var terminal = false

        override fun nextServiceInstance(): AndroidVpnServiceCleanupProcessInstance =
            AndroidVpnServiceCleanupProcessInstance(
                processEpoch = processEpoch,
                serviceInstanceID = AndroidVpnServiceProcessInstanceID(1L),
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
            admittedKey = key
            attempt = executeAttempt
            observer = terminalObserver
            return AndroidVpnServiceCleanupAdmission.Accepted(ticket)
        }

        override fun signal(
            ticket: AndroidVpnServiceCleanupTaskTicket,
            signal: AndroidVpnServiceCleanupSignal,
        ): Boolean = false

        override fun snapshot(): AndroidVpnServiceCleanupAsyncSnapshot = error("not used")

        fun runUntilTerminal(): AndroidVpnServiceCleanupAttemptResult {
            var result: AndroidVpnServiceCleanupAttemptResult
            do {
                check(!terminal)
                attemptID += 1
                result = checkNotNull(attempt).invoke(
                    AndroidVpnServiceCleanupAttemptContext(
                        ticket = ticket,
                        key = checkNotNull(admittedKey),
                        attemptID = attemptID,
                        permit = AndroidVpnServiceCleanupExecutionPermit { !terminal },
                    ),
                )
            } while (result is AndroidVpnServiceCleanupAttemptResult.RetryAfter)
            when (result) {
                AndroidVpnServiceCleanupAttemptResult.Completed -> finish(
                    AndroidVpnServiceCleanupTerminalKind.Succeeded,
                    "completed",
                )
                is AndroidVpnServiceCleanupAttemptResult.FailedPermanent -> finish(
                    AndroidVpnServiceCleanupTerminalKind.FailedPermanent,
                    result.detail,
                )
                is AndroidVpnServiceCleanupAttemptResult.AwaitSignal ->
                    error("recovery fixture unexpectedly waited for a signal")
                is AndroidVpnServiceCleanupAttemptResult.RetryAfter -> error("unreachable")
            }
            return result
        }

        private fun finish(kind: AndroidVpnServiceCleanupTerminalKind, detail: String) {
            terminal = true
            checkNotNull(observer).invoke(
                AndroidVpnServiceCleanupTerminal(
                    ticket = ticket,
                    key = checkNotNull(admittedKey),
                    kind = kind,
                    admittedElapsedMs = 1L,
                    terminalElapsedMs = 2L,
                    attemptCount = attemptID,
                    coalescedAdmissions = 0L,
                    detail = detail,
                    requiresProcessRestart =
                        kind != AndroidVpnServiceCleanupTerminalKind.Succeeded,
                ),
            )
        }
    }

    private fun recoveryDurableCleanupKey(
        generation: Long,
    ) = AndroidVpnServiceCleanupKey.DurableRetirement(
        processEpoch = RECOVERY_CLEANUP_EPOCH,
        serviceOwnerGeneration = generation,
        nativeServiceIdentity = AndroidPlatformNativeRuntimeServiceIdentity(
            processEpoch = RECOVERY_CLEANUP_EPOCH,
            serviceGeneration = generation,
        ),
    )

    private companion object {
        val TEST_OWNER = AndroidTunnelArtifactOwner(
            sessionCursor = AndroidTunnelSessionCursor(
                ref = AndroidTunnelSessionRef("1".repeat(64), 1),
                revision = 1,
                updatedUnixMs = 1,
            ),
            artifact = AndroidTunnelArtifactDescriptor(
                content = AndroidTunnelArtifactContentIdentity("2".repeat(64), 2),
                provenance = AndroidTunnelArtifactProvenance(
                    sourceStateVersion = AndroidCoreStateVersion("s1:${"3".repeat(32)}", 1),
                    smartRouting = false,
                ),
            ),
        )
        val RECOVERY_CLEANUP_EPOCH = AndroidPlatformNativeRuntimeProcessEpoch(
            "pe1:" + "52".repeat(32),
        )
    }
}

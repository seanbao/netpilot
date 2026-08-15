package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnServiceStickyAuthorityRecoveryCoordinationTest {
    @Test
    fun `null sticky callback joins WorkManager recovery and owner-free completion stops newest framework start`() {
        val stoppedStartIds = mutableListOf<Int>()
        var finalized = 0
        val startIds = AndroidVpnServiceStartIdFence { startId ->
            stoppedStartIds += startId
            true
        }
        val recovery = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val workManagerEnvelope = AndroidPlatformNativeServiceIntentContract.decodeStart(
            AndroidPlatformNativeServiceIntentContract.encodeRecovery(
                takeoverRequestGeneration = 7,
            ),
        ) as AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery

        val workManagerStart = startIds.withObservedFrameworkStart(40) {
            startIds.admitValidatedStart(40)
            recovery.admitOrJoin(
                startId = 40,
                takeoverRequestGeneration = workManagerEnvelope.takeoverRequestGeneration,
            )
        }
        assertTrue(workManagerStart is AndroidVpnServiceDurableRecoveryStartAdmission.Started)
        val session = workManagerStart.session
        val running = requireNotNull(
            recovery.beginActor(requireNotNull(recovery.reserveInitialActor(session))),
        )

        val stickyEnvelope = androidVpnServiceFrameworkStartEnvelope(null)
        assertSame(
            AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery,
            stickyEnvelope,
        )
        val stickyStart = startIds.withObservedFrameworkStart(41) {
            startIds.admitValidatedStart(41)
            recovery.admitOrJoin(startId = 41)
        }

        assertTrue(stickyStart is AndroidVpnServiceDurableRecoveryStartAdmission.Joined)
        assertSame(session, stickyStart.session)
        assertEquals(41, requireNotNull(recovery.snapshot(session)).latestStartId)
        assertEquals(
            AndroidVpnServiceDurableRecoveryContinuationState.Running,
            recovery.snapshot().continuationState,
        )
        assertEquals(1L, recovery.snapshot().continuationSequence)
        assertEquals(1, recovery.snapshot().pendingTakeoverRequestCount)

        assertEquals(
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered(1),
            recovery.acknowledgeRunning(running) { generation ->
                AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(generation)
            },
        )
        val terminalStartId = requireNotNull(recovery.settleRunning(running))
        assertEquals(41, terminalStartId)

        startIds.withObservedFrameworkStart(42) {
            // Models a rejected framework callback: it advances only Android's start-ID sequence.
        }
        assertTrue(
            startIds.finalizeIfLatest(terminalStartId) {
                finalized += 1
            },
        )

        assertEquals(listOf(42), stoppedStartIds)
        assertEquals(1, finalized)
        assertNull(recovery.snapshot().serviceStartGeneration)
        assertNull(recovery.snapshot().continuationState)
        assertFalse(recovery.isCurrent(session))
    }

    @Test
    fun `joined sticky and WorkManager recovery failure settles once through latest start ID`() {
        val stoppedStartIds = mutableListOf<Int>()
        var failedCleanup = 0
        val startIds = AndroidVpnServiceStartIdFence { startId ->
            stoppedStartIds += startId
            true
        }
        val recovery = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val stickyEnvelope = androidVpnServiceFrameworkStartEnvelope(null)

        val stickyStart = startIds.withObservedFrameworkStart(50) {
            assertSame(
                AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery,
                stickyEnvelope,
            )
            startIds.admitValidatedStart(50)
            recovery.admitOrJoin(startId = 50)
        }
        val session = stickyStart.session
        val pending = requireNotNull(recovery.reserveInitialActor(session))
        val workManagerEnvelope = AndroidPlatformNativeServiceIntentContract.decodeStart(
            AndroidPlatformNativeServiceIntentContract.encodeRecovery(
                takeoverRequestGeneration = 11,
            ),
        ) as AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery
        val workManagerStart = startIds.withObservedFrameworkStart(51) {
            startIds.admitValidatedStart(51)
            recovery.admitOrJoin(
                startId = 51,
                takeoverRequestGeneration = workManagerEnvelope.takeoverRequestGeneration,
            )
        }

        assertTrue(workManagerStart is AndroidVpnServiceDurableRecoveryStartAdmission.Joined)
        assertSame(session, workManagerStart.session)
        assertEquals(1L, recovery.snapshot().continuationSequence)

        val failedStartId = requireNotNull(recovery.abortPending(pending))
        assertEquals(51, failedStartId)
        assertTrue(
            startIds.finalizeIfLatest(failedStartId) {
                failedCleanup += 1
            },
        )

        assertEquals(listOf(51), stoppedStartIds)
        assertEquals(1, failedCleanup)
        assertNull(recovery.snapshot().serviceStartGeneration)
        assertNull(recovery.snapshot().continuationState)
        assertNull(recovery.abortPending(pending))
    }

    @Test
    fun `durable dispatch supersedes joined WorkManager and sticky recovery without stale stop`() {
        val stoppedStartIds = mutableListOf<Int>()
        var dispatchCleanup = 0
        val startIds = AndroidVpnServiceStartIdFence { startId ->
            stoppedStartIds += startId
            true
        }
        val recovery = AndroidVpnServiceDurableRecoveryStartOwner(
            AndroidVpnServiceDurableStartGenerationFence(),
        )
        val workManagerEnvelope = AndroidPlatformNativeServiceIntentContract.decodeStart(
            AndroidPlatformNativeServiceIntentContract.encodeRecovery(
                takeoverRequestGeneration = 13,
            ),
        ) as AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery
        val workManagerStart = startIds.withObservedFrameworkStart(60) {
            startIds.admitValidatedStart(60)
            recovery.admitOrJoin(
                startId = 60,
                takeoverRequestGeneration = workManagerEnvelope.takeoverRequestGeneration,
            )
        }
        val session = workManagerStart.session
        val running = requireNotNull(
            recovery.beginActor(requireNotNull(recovery.reserveInitialActor(session))),
        )

        val stickyEnvelope = androidVpnServiceFrameworkStartEnvelope(null)
        startIds.withObservedFrameworkStart(61) {
            assertSame(
                AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery,
                stickyEnvelope,
            )
            startIds.admitValidatedStart(61)
            val joined = recovery.admitOrJoin(startId = 61)
            assertTrue(joined is AndroidVpnServiceDurableRecoveryStartAdmission.Joined)
            assertSame(session, joined.session)
        }

        val dispatchEnvelope = AndroidPlatformNativeServiceIntentContract.decodeStart(
            AndroidPlatformNativeServiceIntentContract.encode(
                AndroidPlatformNativeServiceDispatchTicket(
                    effectID = "e1:${"a".repeat(32)}",
                    claimDispatchToken = "sha256:${"b".repeat(64)}",
                ),
            ),
        )
        startIds.withObservedFrameworkStart(62) {
            assertTrue(
                dispatchEnvelope is
                    AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch,
            )
            startIds.admitValidatedStart(62)
            assertEquals(2L, recovery.supersedeForDispatch())
        }

        assertFalse(recovery.isCurrent(session))
        assertNull(recovery.settleRunning(running))
        assertFalse(startIds.finalizeIfLatest(61) { error("stale recovery finalized") })
        assertTrue(
            startIds.finalizeIfLatest(62) {
                dispatchCleanup += 1
            },
        )

        assertEquals(listOf(62), stoppedStartIds)
        assertEquals(1, dispatchCleanup)
        assertNull(recovery.snapshot().serviceStartGeneration)
        assertNull(recovery.snapshot().continuationState)
    }
}

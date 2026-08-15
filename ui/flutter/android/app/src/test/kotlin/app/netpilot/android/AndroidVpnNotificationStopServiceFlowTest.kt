package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnNotificationStopServiceFlowTest {
    @Test
    fun `malformed receiver target is rejected before diagnostics or launch`() {
        var reported = false
        var launched = false

        val result = handOffAndroidVpnNotificationStopToForegroundService(
            target = null,
            reportIngress = { reported = true },
            launch = { launched = true },
        )

        assertEquals(
            AndroidVpnNotificationStopForegroundHandoff.RejectedMalformedTarget,
            result,
        )
        assertFalse(reported)
        assertFalse(launched)
    }

    @Test
    fun `diagnostic failure cannot suppress exact foreground Service handoff`() {
        var launched: AndroidVpnNotificationStopTarget? = null

        val result = handOffAndroidVpnNotificationStopToForegroundService(
            target = TARGET,
            reportIngress = { error("observer failed") },
            launch = { launched = it },
        )

        assertEquals(AndroidVpnNotificationStopForegroundHandoff.Launched, result)
        assertEquals(TARGET, launched)
    }

    @Test
    fun `foreground Service launcher failure is returned synchronously`() {
        val failure = IllegalStateException("FGS rejected")

        val result = handOffAndroidVpnNotificationStopToForegroundService(
            target = TARGET,
            reportIngress = {},
            launch = { throw failure },
        ) as AndroidVpnNotificationStopForegroundHandoff.Failed

        assertSame(failure, result.failure)
    }

    @Test
    fun `cold composition acquisition longer than eight seconds still enters staging`() {
        var elapsedMs = 100L
        var staged = false
        val outcomes = mutableListOf<AndroidVpnNotificationStopResult>()
        val composition = Any()
        val flow = AndroidVpnNotificationStopServiceActorFlow(
            acquireComposition = {
                elapsedMs += 20_000L
                composition
            },
            stageStop = { actual, target, permit ->
                assertSame(composition, actual)
                assertEquals(TARGET, target)
                assertTrue(permit.canContinue())
                staged = true
                AndroidVpnNotificationStopResult.Staged("logical")
            },
            elapsedMs = { elapsedMs },
            reportOutcome = { request, result, recordedElapsedMs ->
                assertEquals(REQUEST, request)
                assertEquals(elapsedMs, recordedElapsedMs)
                outcomes += result
            },
        )

        val execution = flow.execute(REQUEST)

        assertTrue(staged)
        assertSame(composition, execution.composition)
        assertEquals(AndroidVpnNotificationStopResult.Staged("logical"), execution.result)
        assertEquals(listOf(execution.result), outcomes)
    }

    @Test
    fun `fixed CAS budget cancels staging after eight seconds`() {
        var elapsedMs = 500L
        val flow = AndroidVpnNotificationStopServiceActorFlow(
            acquireComposition = { "composition" },
            stageStop = { _, _, permit ->
                assertTrue(permit.canContinue())
                elapsedMs += AndroidVpnNotificationStopServiceRequest.TIMEOUT_MS
                if (permit.canContinue()) {
                    AndroidVpnNotificationStopResult.Staged("unexpected")
                } else {
                    AndroidVpnNotificationStopResult.Cancelled
                }
            },
            elapsedMs = { elapsedMs },
            reportOutcome = { _, _, _ -> },
        )

        val execution = flow.execute(REQUEST)

        assertEquals(AndroidVpnNotificationStopResult.Cancelled, execution.result)
    }

    @Test
    fun `composition failure becomes one observable failed result`() {
        val failure = IllegalStateException("cold rebuild failed")
        val outcomes = mutableListOf<AndroidVpnNotificationStopResult>()
        var stagingCalled = false
        val flow = AndroidVpnNotificationStopServiceActorFlow<Any>(
            acquireComposition = { throw failure },
            stageStop = { _, _, _ ->
                stagingCalled = true
                AndroidVpnNotificationStopResult.NoActiveTunnel
            },
            elapsedMs = { 10L },
            reportOutcome = { request, result, _ ->
                assertEquals(REQUEST, request)
                outcomes += result
            },
        )

        val execution = flow.execute(REQUEST)

        assertFalse(stagingCalled)
        assertEquals(null, execution.composition)
        val result = execution.result as AndroidVpnNotificationStopResult.Failed
        assertSame(failure, result.failure)
        assertEquals(listOf(result), outcomes)
    }

    @Test
    fun `outcome observer failure cannot alter staged result`() {
        val flow = AndroidVpnNotificationStopServiceActorFlow(
            acquireComposition = { "composition" },
            stageStop = { _, _, _ -> AndroidVpnNotificationStopResult.Staged("logical") },
            elapsedMs = { 10L },
            reportOutcome = { _, _, _ -> error("observer failed") },
        )

        assertEquals(
            AndroidVpnNotificationStopResult.Staged("logical"),
            flow.execute(REQUEST).result,
        )
    }

    @Test
    fun `durable outcomes retain Service while terminal non-actions preserve only prior owner`() {
        val durable = listOf<AndroidVpnNotificationStopResult>(
            AndroidVpnNotificationStopResult.Staged("staged"),
            AndroidVpnNotificationStopResult.DurableWakeDeferred("deferred"),
        )
        durable.forEach { result ->
            assertEquals(
                AndroidVpnNotificationStopServiceDisposition.RetainForDurableExecution,
                notificationStopServiceDisposition(result, existingDurableOwner = false),
            )
            assertEquals(
                AndroidVpnNotificationStopServiceDisposition.RetainForDurableExecution,
                notificationStopServiceDisposition(result, existingDurableOwner = true),
            )
        }
        val committed = AndroidVpnNotificationStopResult.Committed("committed")
        listOf(false, true).forEach { existingDurableOwner ->
            assertEquals(
                AndroidVpnNotificationStopServiceDisposition.RetireCommittedOwner,
                notificationStopServiceDisposition(committed, existingDurableOwner),
            )
        }

        val terminal = listOf(
            AndroidVpnNotificationStopResult.NoActiveTunnel,
            AndroidVpnNotificationStopResult.Superseded,
            AndroidVpnNotificationStopResult.Cancelled,
            AndroidVpnNotificationStopResult.Failed("failed", IllegalStateException("failed")),
        )
        terminal.forEach { result ->
            assertEquals(
                AndroidVpnNotificationStopServiceDisposition.StopTransientOwner,
                notificationStopServiceDisposition(result, existingDurableOwner = false),
            )
            assertEquals(
                AndroidVpnNotificationStopServiceDisposition.PreserveExistingDurableOwner,
                notificationStopServiceDisposition(result, existingDurableOwner = true),
            )
        }
    }

    @Test
    fun `two terminal notification-only starts leave cleanup to latest framework ID`() {
        val stopped = mutableListOf<Int>()
        val startFence = AndroidVpnServiceStartIdFence { startID ->
            stopped += startID
            true
        }
        val firstStart = startFence.withObservedFrameworkStart(10) {
            startFence.admitNotificationStart(10)
        }
        val secondStart = startFence.withObservedFrameworkStart(11) {
            startFence.admitNotificationStart(11)
        }
        val ownerGate = AndroidVpnServiceDurableAdmissionGate()

        val first = requireNotNull(
            ownerGate.admitServiceStart(
                isCurrentService = true,
                startID = 10,
                source = AndroidVpnServiceDurableStartSource.NotificationStop,
            ),
        )
        assertFalse(first.preExistingDurableOwner)
        assertTrue(ownerGate.completeNotification(first))
        assertEquals(
            AndroidVpnServiceOwnerFreeNotificationFinalization.Consumed,
            startFence.finalizeOwnerFreeNotification(firstStart) {},
        )

        val second = requireNotNull(
            ownerGate.admitServiceStart(
                isCurrentService = true,
                startID = 11,
                source = AndroidVpnServiceDurableStartSource.NotificationStop,
            ),
        )
        assertFalse(second.preExistingDurableOwner)
        assertTrue(ownerGate.completeNotification(second))
        assertEquals(
            AndroidVpnServiceOwnerFreeNotificationFinalization.Finalized,
            startFence.finalizeOwnerFreeNotification(secondStart) {},
        )
        assertEquals(listOf(11), stopped)
        assertFalse(ownerGate.ownerActive)
    }

    @Test
    fun `transparent terminal notification preserves owner and its framework ID remains consumable`() {
        val stopped = mutableListOf<Int>()
        val startFence = AndroidVpnServiceStartIdFence { startID ->
            stopped += startID
            true
        }
        startFence.withObservedFrameworkStart(20) { startFence.admitValidatedStart(20) }
        val ownerGate = AndroidVpnServiceDurableAdmissionGate()
        requireNotNull(
            ownerGate.admitServiceStart(
                isCurrentService = true,
                startID = 20,
                source = AndroidVpnServiceDurableStartSource.DurableDispatch,
            ),
        )
        val notificationStart = startFence.withObservedFrameworkStart(21) {
            startFence.admitNotificationStart(21)
        }
        val notification = requireNotNull(
            ownerGate.admitServiceStart(
                isCurrentService = true,
                startID = 21,
                source = AndroidVpnServiceDurableStartSource.NotificationStop,
            ),
        )

        assertTrue(notification.preExistingDurableOwner)
        assertTrue(ownerGate.completeNotification(notification))
        assertEquals(
            AndroidVpnServiceNotificationStartResolution.Resolved,
            startFence.resolveNotificationStart(notificationStart),
        )
        assertTrue(ownerGate.releaseDurableOwner())
        assertTrue(startFence.finalizeIfLatest(20) {})
        assertEquals(listOf(21), stopped)
    }

    @Test
    fun `staged notification promotion protects work from later terminal notification`() {
        val stopped = mutableListOf<Int>()
        val startFence = AndroidVpnServiceStartIdFence { startID ->
            stopped += startID
            true
        }
        val stagedStart = startFence.withObservedFrameworkStart(30) {
            startFence.admitNotificationStart(30)
        }
        val ownerGate = AndroidVpnServiceDurableAdmissionGate()
        val staged = requireNotNull(
            ownerGate.admitServiceStart(
                isCurrentService = true,
                startID = 30,
                source = AndroidVpnServiceDurableStartSource.NotificationStop,
            ),
        )
        assertTrue(startFence.promoteNotificationStart(stagedStart))
        assertTrue(ownerGate.promoteNotification(staged))

        val terminalStart = startFence.withObservedFrameworkStart(31) {
            startFence.admitNotificationStart(31)
        }
        val terminal = requireNotNull(
            ownerGate.admitServiceStart(
                isCurrentService = true,
                startID = 31,
                source = AndroidVpnServiceDurableStartSource.NotificationStop,
            ),
        )
        assertTrue(terminal.preExistingDurableOwner)
        assertTrue(ownerGate.completeNotification(terminal))
        assertEquals(
            AndroidVpnServiceNotificationStartResolution.Resolved,
            startFence.resolveNotificationStart(terminalStart),
        )
        assertTrue(stopped.isEmpty())

        assertTrue(ownerGate.releaseDurableOwner())
        assertTrue(startFence.finalizeIfLatest(30) {})
        assertEquals(listOf(31), stopped)
    }

    private companion object {
        val TARGET = AndroidVpnNotificationStopTarget("nst1:${"a".repeat(64)}")
        val REQUEST = AndroidVpnNotificationStopServiceRequest(
            target = TARGET,
            serviceStartID = 7,
            serviceOwnerGeneration = 9,
        )
    }
}

package app.netpilot.android

import app.netpilot.android.AndroidPhysicalNetworkInvalidationReason as Invalidation
import app.netpilot.android.AndroidRoutingNetworkTransport as Transport
import java.net.ConnectException
import java.net.SocketTimeoutException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidUnderlaySelfHealCoordinatorTest {
    @Test
    fun onlyCommittedBindingsResumeHeldStartsAndRetirementCancelsThem() {
        val scheduler = TestScheduler()
        var active = true
        val events = mutableListOf<String>()
        val recovery = AndroidUnderlaySelfHealCoordinator(
            scheduler = scheduler,
            nowMs = { scheduler.now },
            captureConnectionClose = { null },
            isSessionLive = { active },
            recordEvent = {},
            pauseNewStarts = {
                events += "pause"
                val finish: (Boolean) -> Unit = { events += if (it) "resume" else "cancel" }
                finish
            },
        )
        recovery.onBindingChanged(false)
        recovery.beforeRouteCommit(101, Transport.WIFI)
        recovery.onBindingChanged(true)
        recovery.onRouteCommitted()
        assertTrue(events.isEmpty())
        recovery.onRouteInvalidated(101, Invalidation.LOST)
        recovery.onBindingChanged(false)
        recovery.onBindingChanged(false)
        recovery.beforeRouteCommit(102, Transport.WIFI)
        assertEquals(listOf("pause"), events)
        recovery.onBindingChanged(true)
        recovery.onBindingChanged(true)
        recovery.onRouteCommitted()
        active = false
        recovery.onBindingChanged(false)
        assertEquals(listOf("pause", "resume"), events)
        active = true
        recovery.onBindingChanged(false)
        recovery.retire()
        recovery.onBindingChanged(true)
        assertEquals(listOf("pause", "resume", "pause", "cancel"), events)
    }

    @Test
    fun sameHandleRecoveryRequiresThreeSecondsOfBlockedOrSuspendedTime() {
        for (reason in listOf(Invalidation.BLOCKED, Invalidation.SUSPENDED)) {
            for (duration in listOf(2_999L, 3_000L)) {
                val fixture = Fixture()
                fixture.commit(101, Transport.CELLULAR)
                fixture.coordinator.onRouteInvalidated(101, reason)
                fixture.scheduler.advanceBy(2_000)
                fixture.coordinator.onRouteInvalidated(101, reason)
                fixture.scheduler.advanceBy(duration - 2_000)
                fixture.coordinator.onRouteInvalidated(101, Invalidation.UNVALIDATED)
                fixture.scheduler.advanceBy(5_000)
                fixture.commit(101, Transport.CELLULAR)
                fixture.scheduler.advanceBy(300)
                assertEquals("$reason for $duration ms", if (duration >= 3_000) listOf(1) else emptyList<Int>(), fixture.closed)
            }
        }
    }

    @Test
    fun sameHandleRenumberingRetiresFlowsOnlyWhenAnOldAddressOrPrefixDisappears() {
        fun addresses(vararg values: String) = values.map { cidr ->
            requireNotNull(routingAddressIdentity(
                java.net.InetAddress.getByName(cidr.substringBefore('/')), cidr.substringAfter('/').toInt(),
            ))
        }.toSet()
        for ((old, replacement) in listOf(
            "192.0.2.10/24" to "192.0.2.11/24",
            "2001:db8:1::1/64" to "2001:db8:2::1/64",
        )) {
            val f = Fixture()
            fun commit(vararg cidrs: String) {
                f.coordinator.beforeRouteCommit(101, Transport.WIFI, "wlan0", addresses(*cidrs))
                f.coordinator.onRouteCommitted()
            }
            commit(old)
            commit(old, replacement)
            f.scheduler.advanceBy(300)
            assertTrue(f.closed.isEmpty())
            commit(replacement)
            f.scheduler.advanceBy(300)
            assertEquals(listOf(1), f.closed)
        }
        val f = Fixture()
        for (temporary in listOf("2001:db8:1::a/64", "2001:db8:1::b/64")) {
            f.coordinator.beforeRouteCommit(101, Transport.WIFI, "wlan0", addresses("2001:db8:1::1/64", temporary))
            f.coordinator.onRouteCommitted()
        }
        f.scheduler.advanceBy(300)
        assertTrue(f.closed.isEmpty())
    }

    @Test
    fun wakeOnChangedPathRetiresOldFlowsAndPreservesPostHandoffFlows() {
        val f = Fixture()
        val flows = mutableMapOf("ssh" to 0)
        f.closeAction = {
            val count = flows.size
            flows.entries.removeAll { it.value < f.checkpoints }
            count - flows.size
        }
        var refreshed = 0
        val wake = AndroidPowerWakeSelfHealCoordinator(
            { f.scheduler.now }, { f.scheduler.now }, { true }, f.scheduler,
            captureIdleRefresh = { { refreshed++ } }, isSessionLive = { true }, recordEvent = {},
        )
        f.commit(101, Transport.WIFI)
        f.commit(202, Transport.CELLULAR)
        flows["new download"] = f.checkpoints
        wake.onDeviceIdleModeChanged(false)
        f.scheduler.advanceBy(300)
        assertEquals(1, refreshed)
        assertEquals(listOf(1), f.closed)
        assertEquals(setOf("new download"), flows.keys)
    }

    @Test
    fun initialUnderlayAndSameHandleCapabilityChangesNeverScheduleAFlush() {
        val fixture = Fixture()
        fixture.coordinator.onRouteInvalidated(101, Invalidation.CALLBACK_UNAVAILABLE)
        fixture.commit(101, Transport.WIFI)
        fixture.commit(101, Transport.WIFI)
        fixture.coordinator.onRouteInvalidated(101, Invalidation.UNVALIDATED)
        fixture.commit(101, Transport.WIFI)
        fixture.coordinator.onRouteInvalidated(101, Invalidation.SUSPENDED)
        fixture.commit(101, Transport.WIFI)
        fixture.coordinator.onRouteInvalidated(101, Invalidation.REPLACED_AWAITING_METADATA)
        fixture.commit(101, Transport.WIFI)
        fixture.scheduler.advanceBy(5_000)

        assertEquals(0, fixture.checkpoints)
        assertTrue(fixture.scheduler.tickets.isEmpty())
        assertTrue(fixture.events.isEmpty())
    }

    @Test
    fun wifiToCellularClosesOnceAfterTheRouteIsPublishedAndSettled() {
        val fixture = Fixture()
        fixture.commit(101, Transport.WIFI)
        fixture.coordinator.beforeRouteCommit(202, Transport.CELLULAR)
        assertTrue(fixture.scheduler.tickets.isEmpty())
        fixture.coordinator.onRouteCommitted()
        fixture.scheduler.advanceBy(299)
        assertTrue(fixture.closed.isEmpty())
        fixture.commit(202, Transport.CELLULAR)
        fixture.scheduler.advanceBy(1)
        fixture.scheduler.advanceBy(5_000)

        assertEquals(listOf(1), fixture.closed)
        assertEquals(1, fixture.scheduler.tickets.size)
        assertEquals(
            listOf("underlay_self_heal_triggered kind=switched transport=wifi->cellular elapsed_ms=0 result=ok closed=1"),
            fixture.events,
        )
    }

    @Test
    fun deadZoneHealsOnlyAfterRestorationEvenWhenTheHandleIsReused() {
        for (reason in listOf(Invalidation.LOST, Invalidation.CALLBACK_UNAVAILABLE, Invalidation.LINK_ADDRESSES_MISSING)) {
            val fixture = Fixture()
            fixture.commit(101, Transport.WIFI)
            fixture.coordinator.onRouteInvalidated(101, reason)
            fixture.scheduler.advanceBy(5_000)
            assertTrue(fixture.scheduler.tickets.isEmpty())

            fixture.commit(101, Transport.WIFI)
            fixture.scheduler.advanceBy(300)

            assertEquals(listOf(1), fixture.closed)
            assertTrue(fixture.events.single().contains("kind=recovered transport=wifi->wifi"))
        }
    }

    @Test
    fun rapidFlapUsesOneCutoffFromTheFinalRoute() {
        val fixture = Fixture()
        fixture.commit(101, Transport.WIFI)
        fixture.coordinator.onRouteInvalidated(101, Invalidation.REPLACED_AWAITING_METADATA)
        fixture.commit(202, Transport.CELLULAR)
        fixture.scheduler.advanceBy(275)
        fixture.coordinator.onRouteInvalidated(202, Invalidation.REPLACED_AWAITING_METADATA)
        fixture.commit(303, Transport.WIFI)

        fixture.scheduler.advanceBy(299)
        assertTrue(fixture.closed.isEmpty())
        fixture.scheduler.advanceBy(1)
        fixture.scheduler.advanceBy(5_000)

        assertEquals(listOf(2), fixture.closed)
        assertTrue(fixture.events.single().contains("kind=switched transport=wifi->wifi"))
    }

    @Test
    fun eventsDuringAFlushAndCooldownGetOneTrailingPass() {
        val fixture = Fixture()
        fixture.commit(101, Transport.WIFI)
        fixture.commit(202, Transport.CELLULAR)
        fixture.closeAction = {
            fixture.commit(303, Transport.WIFI)
            fixture.scheduler.advanceBy(500)
            assertEquals(listOf(1), fixture.closed)
            fixture.closeAction = { 1 }
            1
        }
        fixture.scheduler.advanceBy(300)
        fixture.commit(404, Transport.CELLULAR)
        fixture.scheduler.advanceBy(999)
        assertEquals(listOf(1), fixture.closed)

        fixture.scheduler.advanceBy(1)
        fixture.scheduler.advanceBy(5_000)

        assertEquals(listOf(1, 3), fixture.closed)
        assertEquals(listOf(300L, 1_800L), fixture.closeTimes)
        assertEquals(2, fixture.events.size)
    }

    @Test
    fun aCanceledDispatchAndLateCallbacksCannotHealAfterRetirement() {
        val fixture = Fixture()
        fixture.commit(101, Transport.WIFI)
        fixture.commit(202, Transport.CELLULAR)
        val canceled = fixture.scheduler.tickets.single()
        fixture.coordinator.retire()
        fixture.commit(303, Transport.WIFI)

        assertTrue(canceled.canceled)
        canceled.run()
        fixture.scheduler.advanceBy(5_000)

        assertEquals(1, fixture.checkpoints)
        assertTrue(fixture.closed.isEmpty())
        assertTrue(fixture.events.isEmpty())
    }

    @Test
    fun anInFlightCloseCannotPublishAfterRetirement() {
        val fixture = Fixture()
        fixture.commit(101, Transport.WIFI)
        fixture.commit(202, Transport.CELLULAR)
        fixture.closeAction = {
            fixture.commit(303, Transport.WIFI)
            fixture.coordinator.retire()
            1
        }
        fixture.scheduler.advanceBy(5_000)

        assertEquals(listOf(1), fixture.closed)
        assertTrue(fixture.events.isEmpty())
        assertEquals(1, fixture.scheduler.tickets.size)
    }

    @Test
    fun losingTheLiveSessionBeforeDispatchSuppressesTheClose() {
        val fixture = Fixture()
        fixture.commit(101, Transport.WIFI)
        fixture.commit(202, Transport.CELLULAR)
        fixture.sessionLive = false
        fixture.scheduler.advanceBy(5_000)

        assertTrue(fixture.closed.isEmpty())
        assertTrue(fixture.events.isEmpty())
    }

    @Test
    fun aRetiredSessionCannotAdvanceItsSuccessorsGeneration() {
        val fixture = Fixture()
        fixture.commit(101, Transport.WIFI)
        fixture.sessionLive = false
        fixture.commit(202, Transport.CELLULAR)
        assertEquals(0, fixture.checkpoints)
    }

    @Test
    fun busyAndTimeoutRetryTheSameCutoffUntilItCompletes() {
        val fixture = Fixture()
        fixture.commit(101, Transport.WIFI)
        fixture.commit(202, Transport.CELLULAR)
        fixture.closeAction = {
            when (fixture.closed.size) {
                1 -> -1
                2 -> throw SocketTimeoutException()
                else -> 3
            }
        }
        fixture.scheduler.advanceBy(30_000)
        assertEquals(listOf(1, 1, 1), fixture.closed)
        assertEquals(listOf(300L, 1_800L, 4_800L), fixture.closeTimes)
        assertTrue(fixture.events.last().endsWith("result=ok closed=3"))
    }

    @Test
    fun retriesAreBoundedAndPermanentFailuresAreTerminal() {
        for (busy in listOf(true, false)) {
            val fixture = Fixture()
            fixture.commit(101, Transport.WIFI)
            fixture.commit(202, Transport.CELLULAR)
            fixture.closeAction = { if (busy) -1 else throw ConnectException("private address") }
            fixture.scheduler.advanceBy(60_000)
            assertEquals(if (busy) 4 else 1, fixture.closed.size)
            assertTrue(fixture.events.last().endsWith(if (busy) "result=retry_exhausted" else "result=failed"))
            assertTrue(fixture.events.none { "private address" in it })
        }
    }

    @Test
    fun routeTransactionCapturesOnlyAfterVpnAndDnsSucceedIncludingOnRetry() {
        val scheduler = TestScheduler()
        val epoch = AndroidVpnPhysicalEpoch(serviceGeneration = 1, tunGeneration = 2)
        val owner = Any()
        val gate = AndroidAppliedRouteLeaseGate<Any, String>()
        val events = mutableListOf<String>()
        var dnsReady = false
        val pauses = mutableListOf<String>()
        val fixture = AndroidUnderlaySelfHealCoordinator(
            scheduler = scheduler,
            nowMs = { scheduler.now },
            captureConnectionClose = {
                assertNull(gate.currentLease(owner))
                events += "capture"
                val close: () -> Int = {
                    assertEquals(202L, gate.currentLease(owner)?.key?.networkHandle)
                    events += "close"
                    1
                }
                close
            },
            isSessionLive = { true },
            recordEvent = {},
            pauseNewStarts = {
                pauses += "before:" + gate.currentLease(owner)?.key?.networkHandle
                val resume: (Boolean) -> Unit = { ready ->
                    pauses += "after:" + (if (ready) gate.currentLease(owner)?.key?.networkHandle else null)
                }
                resume
            },
        )
        val effects = object : AndroidUnderlayEffects<String> {
            override fun setVpnUnderlay(key: AndroidUnderlayKey, network: String): Result<Unit> {
                events += "vpn:$network"
                return Result.success(Unit)
            }

            override fun publishMihomoDns(key: AndroidUnderlayKey, dnsServers: List<String>): Result<Unit> {
                val handle = key.networkHandle
                events += "dns:$handle"
                return if (handle == 202L && !dnsReady) {
                    Result.failure(IllegalStateException("DNS failure"))
                } else {
                    Result.success(Unit)
                }
            }

            override fun clearAppliedRoute(physicalEpoch: AndroidVpnPhysicalEpoch) = Result.success(Unit)
        }
        val transaction = AndroidUnderlayTransaction(
            owner = owner,
            physicalEpoch = epoch,
            monitorGeneration = 3,
            effects = effects,
            leaseGate = gate,
            serialExecutor = AndroidUnderlaySerialExecutor { it() },
            retryScheduler = scheduler,
            retryPolicy = AndroidUnderlayRetryPolicy(initialDelayMs = 100),
            nowMs = { scheduler.now },
            selfHeal = fixture,
            routeBindingChanged = { key -> pauses += "source:" + key?.networkHandle },
        )
        transaction.observe(AndroidUnderlayCandidate(
            key = AndroidUnderlayKey(epoch, 3, 1, 101),
            network = "wifi",
            dnsServers = listOf("192.0.2.53"),
            transport = Transport.WIFI,
        ))
        transaction.observe(AndroidUnderlayCandidate(
            key = AndroidUnderlayKey(epoch, 3, 2, 202),
            network = "cellular",
            dnsServers = listOf("192.0.2.54"),
            transport = Transport.CELLULAR,
        ))
        assertEquals(listOf("vpn:wifi", "dns:101", "vpn:cellular", "dns:202", "vpn:wifi", "dns:101"), events)
        assertEquals(
            listOf("source:101", "before:101", "source:null", "source:101", "after:101"),
            pauses,
        )
        dnsReady = true
        scheduler.advanceBy(100)
        assertEquals(listOf("vpn:cellular", "dns:202", "capture"), events.takeLast(3))
        assertEquals(listOf("before:101", "source:null", "source:202", "after:202"), pauses.takeLast(4))
        scheduler.advanceBy(300)
        assertEquals("close", events.last())
    }

    private class Fixture {
        val scheduler = TestScheduler()
        val closed = mutableListOf<Int>()
        val closeTimes = mutableListOf<Long>()
        val events = mutableListOf<String>()
        var checkpoints = 0
        var closeAction: () -> Int = { 1 }
        var sessionLive = true
        val coordinator = AndroidUnderlaySelfHealCoordinator(
            scheduler = scheduler,
            nowMs = { scheduler.now },
            captureConnectionClose = {
                val checkpoint = ++checkpoints
                val close: () -> Int = {
                    closed += checkpoint
                    closeTimes += scheduler.now
                    closeAction()
                }
                close
            },
            isSessionLive = { sessionLive },
            recordEvent = events::add,
        )

        fun commit(handle: Long, transport: Transport) {
            coordinator.beforeRouteCommit(handle, transport)
            coordinator.onRouteCommitted()
        }
    }

    private class TestScheduler : AndroidUnderlayRetryScheduler {
        class Ticket(val at: Long, val run: () -> Unit) {
            var canceled = false
            var dispatched = false
        }

        val tickets = mutableListOf<Ticket>()
        var now = 0L
            private set

        override fun schedule(delayMs: Long, action: () -> Unit): AndroidUnderlayRetryCancellation {
            val ticket = Ticket(now + delayMs, action)
            tickets += ticket
            return AndroidUnderlayRetryCancellation { ticket.canceled = true }
        }

        fun advanceBy(deltaMs: Long) {
            val target = now + deltaMs
            while (true) {
                val next = tickets.filter { !it.canceled && !it.dispatched && it.at <= target }
                    .minByOrNull { it.at } ?: break
                now = maxOf(now, next.at)
                next.dispatched = true
                next.run()
            }
            now = maxOf(now, target)
        }
    }
}

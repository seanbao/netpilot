package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPhysicalUnderlayCoordinatorTest {
    @Test
    fun exhaustedBindingKeepsTheStartGatePausedUntilFreshRouteAndDnsBothCommit() {
        for (dns in listOf(false, true)) {
            val events = mutableListOf<String>()
            val finishes = mutableListOf<Boolean>()
            var starts = 0
            val recovery = AndroidUnderlaySelfHealCoordinator(
                scheduler = RecordingRetryScheduler(),
                nowMs = { 1_000L },
                captureConnectionClose = { null },
                isSessionLive = { true },
                recordEvent = events::add,
                pauseNewStarts = {
                    starts++
                    val finish: (Boolean) -> Unit = { finishes += it }
                    finish
                },
            )
            val f = Fixture(selfHeal = recovery)
            f.attachWifi()
            val coordinator = f.coordinator
            try {
                coordinator.requestWakeRecovery()
                assertNull(f.registration.wake)
                f.invalidated(2, 101, AndroidPhysicalNetworkInvalidationReason.BLOCKED)
                val failure = IllegalStateException("must not be logged")
                if (dns) f.effects.dnsFailure = failure else f.effects.underlayFailure = failure
                f.ready(3, 101, "wifi")
                coordinator.requestWakeRecovery()
                assertNull(f.registration.wake)
                f.scheduler.runNext()
                assertNull(f.registration.wake)
                f.scheduler.runNext()
                assertEquals(1, f.registration.posts)
                assertEquals(1, starts)
                assertNull(coordinator.currentRouteLease(f.owner))
                val stage = if (dns) "DNS_PUBLICATION_FAILED" else "UNDERLAY_APPLY_FAILED"
                assertEquals(listOf(
                    "underlay_invalidated reason=BLOCKED",
                    "underlay_unbound reason=RETRY_EXHAUSTED stage=$stage",
                ), events)
                repeat(8) { coordinator.requestWakeRecovery() }
                assertEquals(1, f.registration.posts)
                assertTrue(checkNotNull(f.registration.wake).invoke())
                assertNull(coordinator.currentRouteLease(f.owner))
                assertTrue(finishes.isEmpty())
                f.effects.dnsFailure = null
                f.effects.underlayFailure = null
                f.invalidated(4, null, AndroidPhysicalNetworkInvalidationReason.AWAITING_NETWORK)
                f.ready(5, 101, "wifi", listOf("192.0.2.54"))
                assertEquals(5L, coordinator.currentRouteLease(f.owner)?.key?.networkRevision)
                assertEquals("dns:101:192.0.2.54", f.effects.events.last())
                assertEquals(listOf(true), finishes)
                assertEquals(listOf(
                    "underlay_wake_route result=retrying", "underlay_wake_route result=restored",
                ), events.takeLast(2))
                coordinator.requestWakeRecovery()
                assertEquals(1, f.registration.posts)
            } finally {
                coordinator.stopAndAwait()
            }
        }
    }

    @Test
    fun onlyExhaustionOnTheSameUnboundRevisionConsumesTheWakeOnce() {
        for (race in listOf("success", "superseded", "retired", "inactive", "exhausted")) {
            var live = true
            val recovery = AndroidUnderlaySelfHealCoordinator(
                RecordingRetryScheduler(), { 0L }, { null }, { live }, {},
            )
            val f = Fixture(selfHeal = recovery)
            f.attachWifi()
            try {
                f.invalidated(2, 101, AndroidPhysicalNetworkInvalidationReason.LOST)
                f.effects.dnsFailure = IllegalStateException()
                f.ready(3, 101, "wifi")
                f.scheduler.runNext()
                repeat(4) { f.coordinator.requestWakeRecovery() }
                assertEquals(0, f.registration.posts)
                when (race) {
                    "success" -> f.effects.dnsFailure = null
                    "superseded" -> {
                        f.ready(4, 101, "wifi")
                        f.scheduler.runNext()
                    }
                    "retired" -> f.coordinator.retireSelfHeal()
                    "inactive" -> live = false
                }
                f.scheduler.runNext()
                assertEquals(race, if (race == "exhausted") 1 else 0, f.registration.posts)
                if (race == "success") {
                    assertEquals(3L, f.coordinator.currentRouteLease(f.owner)?.key?.networkRevision)
                }
                if (race == "exhausted") {
                    assertTrue(checkNotNull(f.registration.wake).invoke())
                    f.ready(4, 101, "wifi")
                    f.scheduler.runNext()
                    f.scheduler.runNext()
                    assertNull(f.coordinator.currentRouteLease(f.owner))
                    assertEquals(1, f.registration.posts)
                }
            } finally {
                f.coordinator.stopAndAwait()
            }
        }
    }

    @Test
    fun oneWakeDuringFirstPublicationIsDeferredUntilTheExactRetryExhausts() {
        for (fails in listOf(false, true)) {
            val recovery = AndroidUnderlaySelfHealCoordinator(
                RecordingRetryScheduler(), { 0L }, { null }, { true }, {},
            )
            val f = Fixture(selfHeal = recovery)
            f.attachWifi()
            try {
                f.invalidated(2, 101, AndroidPhysicalNetworkInvalidationReason.BLOCKED)
                var calls = 0
                f.effects.onDns = {
                    if (++calls == 1) f.coordinator.requestWakeRecovery()
                    if (fails) Result.failure(IllegalStateException()) else Result.success(Unit)
                }
                f.ready(3, 101, "wifi")
                assertEquals(0, f.registration.posts)
                if (fails) {
                    f.scheduler.runNext()
                    assertEquals(0, f.registration.posts)
                    f.scheduler.runNext()
                    assertEquals(1, f.registration.posts)
                } else {
                    assertEquals(3L, f.coordinator.currentRouteLease(f.owner)?.key?.networkRevision)
                }
            } finally {
                f.coordinator.stopAndAwait()
            }
        }
    }

    @Test
    fun reobservationCoalescesAdjacentBroadcastsButNotTheNextWakeAfterDeepSleep() {
        var elapsed = 0L
        val recovery = AndroidUnderlaySelfHealCoordinator(
            RecordingRetryScheduler(), { elapsed }, { null }, { true }, {},
        )
        // The fixture holds nanoTime constant, just as a suspended CPU can.
        val f = Fixture(selfHeal = recovery)
        f.attachWifi()
        try {
            f.invalidated(2, 101, AndroidPhysicalNetworkInvalidationReason.BLOCKED)
            f.coordinator.requestWakeRecovery()
            assertTrue(checkNotNull(f.registration.wake).invoke())
            elapsed = 1_999L
            f.coordinator.requestWakeRecovery()
            assertEquals(1, f.registration.posts)
            elapsed += TimeUnit.HOURS.toMillis(8)
            f.coordinator.requestWakeRecovery()
            assertEquals(2, f.registration.posts)
            assertTrue(checkNotNull(f.registration.wake).invoke())
            assertNull(f.coordinator.currentRouteLease(f.owner))
        } finally {
            f.coordinator.stopAndAwait()
        }
    }

    @Test
    fun blockedOrLostRouteRechecksAreFencedByLiveSessionAndSourceRevision() {
        for (race in listOf("recovered", "replaced", "retired", "stopped", "inactive", "rejected")) {
            var live = true
            val events = mutableListOf<String>()
            val recovery = AndroidUnderlaySelfHealCoordinator(
                RecordingRetryScheduler(), { 0L }, { null }, { live }, events::add,
            )
            val f = Fixture(selfHeal = recovery)
            f.attachWifi()
            try {
                f.invalidated(2, 101, AndroidPhysicalNetworkInvalidationReason.LOST)
                f.coordinator.requestWakeRecovery()
                val check = checkNotNull(f.registration.wake)
                when (race) {
                    "recovered" -> f.ready(3, 101, "wifi")
                    "replaced" -> f.invalidated(3, 202, AndroidPhysicalNetworkInvalidationReason.BLOCKED)
                    "retired" -> f.coordinator.retireSelfHeal()
                    "stopped" -> f.coordinator.stopAndAwait()
                    "inactive" -> live = false
                    "rejected" -> f.registration.canRegister = false
                }
                assertFalse(check())
                assertFalse(events.any { it.contains("retrying") || it.contains("restored") })
                if (race == "rejected") {
                    assertEquals("underlay_wake_route result=rejected", events.last())
                    f.registration.canRegister = true
                    f.coordinator.requestWakeRecovery()
                    assertTrue(checkNotNull(f.registration.wake).invoke())
                    assertNull(f.coordinator.currentRouteLease(f.owner))
                    f.coordinator.requestWakeRecovery()
                    assertEquals(2, f.registration.posts)
                }
            } finally {
                f.coordinator.stopAndAwait()
            }
        }
    }

    @Test
    fun exhaustedCandidateWithRestoredPreviousLeaseNeverReplacesAHealthyListener() {
        val recovery = AndroidUnderlaySelfHealCoordinator(
            RecordingRetryScheduler(), { 0L }, { null }, { true }, {},
        )
        val f = Fixture(selfHeal = recovery)
        f.attachWifi()
        try {
            f.effects.onDns = { key ->
                if (key.networkRevision == 2L) Result.failure(IllegalStateException()) else Result.success(Unit)
            }
            f.ready(2, 101, "wifi", listOf("192.0.2.54"))
            f.scheduler.runNext()
            f.scheduler.runNext()
            f.coordinator.requestWakeRecovery()
            assertNull(f.registration.wake)
            assertEquals(1L, f.coordinator.currentRouteLease(f.owner)?.key?.networkRevision)
        } finally {
            f.coordinator.stopAndAwait()
        }
    }

    @Test
    fun anUnusableCellularCandidateDoesNotRetireDownloadsWhenTheSameWifiReturns() {
        val scheduler = RecordingRetryScheduler()
        var captures = 0
        var closed = 0
        val recovery = AndroidUnderlaySelfHealCoordinator(
            scheduler = scheduler,
            nowMs = { 1_000L },
            captureConnectionClose = {
                captures++
                { ++closed }
            },
            isSessionLive = { true },
            recordEvent = {},
        )
        val fixture = Fixture(selfHeal = recovery)
        val reducer = AndroidPhysicalNetworkReducer<String>(
            MONITOR_GENERATION, AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
        )
        val callbacks = AndroidPhysicalNetworkCallbackDispatcher(reducer) { fixture.publish(it) }
        val capabilities = AndroidPhysicalNetworkCapabilities(
            hasInternet = true, isVpn = false, validated = true, notSuspended = true,
            notMetered = true, notCongested = true, transport = AndroidRoutingNetworkTransport.WIFI,
        )
        val wifiLink = AndroidPhysicalNetworkLinkProperties("wlan0", 1, listOf("192.0.2.53"))
        fun wifiAvailable() {
            callbacks.accept(AndroidPhysicalNetworkAvailable("wifi", 101))
            callbacks.accept(AndroidPhysicalNetworkCapabilitiesChanged(101, capabilities))
            callbacks.accept(AndroidPhysicalNetworkLinkPropertiesChanged(101, wifiLink))
        }
        try {
            fixture.coordinator.start()
            wifiAvailable()
            val bootstrap = fixture.coordinator.awaitBootstrapCandidate(0)
            fixture.coordinator.attachEstablishedVpn(fixture.owner, bootstrap)

            callbacks.accept(AndroidPhysicalNetworkAvailable("cellular", 202))
            callbacks.accept(AndroidPhysicalNetworkCapabilitiesChanged(202, capabilities.copy(
                transport = AndroidRoutingNetworkTransport.CELLULAR, validated = false,
            )))
            callbacks.accept(AndroidPhysicalNetworkLinkPropertiesChanged(202,
                AndroidPhysicalNetworkLinkProperties("rmnet0", 2, emptyList(), ipv4Available = false)))
            callbacks.accept(AndroidPhysicalNetworkLost(202))
            assertNull(fixture.coordinator.currentRouteLease(fixture.owner))
            wifiAvailable()
            assertEquals(101L, fixture.coordinator.currentRouteLease(fixture.owner)?.key?.networkHandle)
            assertEquals(0, captures)

            // Losing the committed Wi-Fi itself still retires its old flows once it recovers.
            callbacks.accept(AndroidPhysicalNetworkLost(101))
            wifiAvailable()
            assertEquals(1, captures)
            scheduler.runNext()
            assertEquals(1, closed)
        } finally {
            fixture.coordinator.stopAndAwait()
        }
    }

    @Test
    fun oldSocketLeaseIsAlreadyRejectedInsideRoutingRevocationListener() {
        val authority = AndroidRoutingNetworkContextAuthority
        authority.resetForTest()
        val fixture = Fixture(routingContextSink = authority)
        try {
            fixture.attachWifi()
            var previous = checkNotNull(fixture.routeGate.currentLease(fixture.owner))
            val observations = mutableListOf<Pair<Long?, Boolean>>()
            val subscription = authority.subscribe {
                if (authority.snapshot() == null) {
                    // The listener can synchronously call native code that opens another socket.
                    // Record results here; the authority isolates exceptions from listeners.
                    observations += fixture.routeGate.current(fixture.owner)?.key?.networkRevision to
                        (fixture.routeGate.use(previous) {} is AndroidAppliedRouteLeaseUse.Rejected)
                }
            }
            try {
                fixture.effects.onDns = { key ->
                    if (key.networkRevision == 2L) Result.failure(IllegalStateException("dns"))
                    else Result.success(Unit)
                }
                fixture.ready(2, 101, "wifi", listOf("192.0.2.54"))
                assertEquals(1L, authority.snapshot()?.revision)
                assertFalse(fixture.routeGate.isCurrent(previous))
                previous = checkNotNull(fixture.routeGate.currentLease(fixture.owner))
                fixture.ready(3, 202, "cellular")
                assertEquals(3L, authority.snapshot()?.revision)
                previous = checkNotNull(fixture.routeGate.currentLease(fixture.owner))
                fixture.invalidated(4, 202, AndroidPhysicalNetworkInvalidationReason.LOST)
                assertNull(authority.snapshot())
                fixture.ready(5, 101, "wifi")
                previous = checkNotNull(fixture.routeGate.currentLease(fixture.owner))
                fixture.invalidated(6, 101, AndroidPhysicalNetworkInvalidationReason.UNVALIDATED)
                assertNull(authority.snapshot())
                assertEquals(List(4) { null to true }, observations)
            } finally {
                subscription.close()
            }
        } finally {
            fixture.coordinator.stopAndAwait()
            authority.resetForTest()
        }
    }

    @Test
    fun routingContextFollowsCommittedDnsThroughRollbackAndRetry() {
        val authority = AndroidRoutingNetworkContextAuthority
        for (recover in listOf(true, false)) {
            authority.resetForTest()
            val fixture = Fixture(routingContextSink = authority)
            try {
                fixture.coordinator.start()
                fixture.ready(1L, 101L, "wifi")
                assertNull(authority.snapshot())
                val bootstrap = fixture.coordinator.awaitBootstrapCandidate(0L)
                fixture.coordinator.attachEstablishedVpn(fixture.owner, bootstrap)
                assertEquals(1L, authority.snapshot()?.revision)

                val observations = mutableListOf<Long?>()
                var rejectNewDns = true
                fixture.effects.onDns = { key ->
                    observations += authority.snapshot()?.revision
                    if (rejectNewDns && key.networkRevision == 2L) {
                        Result.failure(IllegalStateException("DNS update rejected"))
                    } else Result.success(Unit)
                }
                fixture.ready(2L, 101L, "wifi", listOf("192.0.2.54"))
                assertEquals(1L, authority.snapshot()?.revision)
                assertEquals(1L, fixture.coordinator.currentRouteLease(fixture.owner)?.key?.networkRevision)
                rejectNewDns = !recover
                fixture.scheduler.runNext()
                if (!recover) fixture.scheduler.runNext()
                val expectedRevision = if (recover) 2L else 1L
                assertEquals(expectedRevision, authority.snapshot()?.revision)
                assertEquals(expectedRevision, fixture.coordinator.currentRouteLease(fixture.owner)?.key?.networkRevision)
                assertNull(fixture.coordinator.snapshot().transaction?.retry)
                assertTrue(observations.isNotEmpty() && observations.all { it == null })

                fixture.effects.onDns = { key ->
                    if (key.networkHandle == 202L) Result.failure(IllegalStateException("Cellular DNS unavailable"))
                    else Result.success(Unit)
                }
                fixture.ready(3L, 202L, "cellular")
                fixture.invalidated(4L, 202L, AndroidPhysicalNetworkInvalidationReason.LOST)
                assertEquals(expectedRevision, authority.snapshot()?.revision)
                assertEquals(101L, fixture.coordinator.currentRouteLease(fixture.owner)?.key?.networkHandle)
                fixture.invalidated(5L, 101L, AndroidPhysicalNetworkInvalidationReason.LOST)
                assertNull(authority.snapshot())
            } finally {
                fixture.coordinator.stopAndAwait()
                authority.resetForTest()
            }
        }
    }

    @Test
    fun failedDnsRollbackOnScheduledRetryRetiresTheRegistrationWithoutAnotherCallback() {
        val fixture = Fixture()
        fixture.attachWifi()
        // Keep the old route on the first failure. On retry even the old DNS is unavailable.
        fixture.effects.onDns = { key ->
            if (key.networkRevision == 1L) Result.success(Unit)
            else Result.failure(IllegalStateException("new DNS rejected"))
        }
        fixture.ready(2L, 101L, "wifi", listOf("192.0.2.54"))
        assertEquals(1L, fixture.coordinator.currentRouteLease(fixture.owner)?.key?.networkRevision)
        fixture.effects.onDns = { Result.failure(IllegalStateException("DNS unavailable")) }
        fixture.scheduler.runNext()

        val pending = fixture.coordinator.snapshot()
        assertEquals(AndroidUnderlayFailureKind.ROLLBACK_FAILED, pending.transaction?.lastFailure?.kind)
        assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING, pending.phase)
        assertFalse(pending.registrationActive)
        assertTrue(pending.registrationClosed)
        assertNull(fixture.coordinator.currentRouteLease(fixture.owner))
        assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.coordinator.awaitAttachedRoute(fixture.owner, timeoutMs = 0L)
        }

        fixture.ready(3L, 202L, "cellular")
        assertEquals(pending.acceptedSourceUpdateCount, fixture.coordinator.snapshot().acceptedSourceUpdateCount)
        assertTrue(fixture.coordinator.stopAndAwait())
        assertEquals(1, fixture.registration.unregisterCount)
        assertEquals(1, fixture.effects.events.count { it == "clear" })
    }

    @Test
    fun exactBootstrapCommitsUnderlayDnsAndRouteBeforeAttachReturns() {
        val fixture = Fixture()
        assertTrue(fixture.coordinator.start())
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")
        val bootstrap = fixture.coordinator.awaitBootstrapCandidate(timeoutMs = 0L)

        assertEquals(
            AndroidPhysicalUnderlayBootstrapUse.Accepted("builder:wifi"),
            fixture.coordinator.useBootstrapLease(bootstrap) { "builder:${it.network}" },
        )
        assertTrue(fixture.coordinator.attachEstablishedVpn(fixture.owner, bootstrap))

        val evidence = fixture.coordinator.snapshot()
        val route = fixture.coordinator.currentRouteLease(fixture.owner)
        assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED, evidence.phase)
        assertTrue(evidence.transaction?.ready == true)
        assertEquals(bootstrap.key, route?.key)
        assertEquals(
            listOf("underlay:101:wifi", "dns:101:192.0.2.53"),
            fixture.effects.events,
        )
        assertFalse(fixture.coordinator.attachEstablishedVpn(fixture.owner, bootstrap))
    }

    @Test
    fun invalidatedBootstrapLeaseCannotConfigureBuilderOrAttach() {
        val fixture = Fixture()
        fixture.coordinator.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")
        val bootstrap = fixture.coordinator.awaitBootstrapCandidate(timeoutMs = 0L)
        fixture.invalidated(
            revision = 2L,
            previousHandle = 101L,
            reason = AndroidPhysicalNetworkInvalidationReason.LOST,
        )

        assertEquals(
            AndroidPhysicalUnderlayBootstrapUse.Rejected,
            fixture.coordinator.useBootstrapLease(bootstrap) { error("must not run") },
        )
        assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.coordinator.attachEstablishedVpn(fixture.owner, bootstrap)
        }
        assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.FAILED, fixture.coordinator.snapshot().phase)
        assertEquals(1, fixture.registration.unregisterCount)
        assertNull(fixture.coordinator.currentRouteLease(fixture.owner))
    }

    @Test
    fun builderCandidateCannotBeCommittedAfterAtoBReplacement() {
        val fixture = Fixture()
        fixture.coordinator.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")
        val wifi = fixture.coordinator.awaitBootstrapCandidate(timeoutMs = 0L)
        assertTrue(
            fixture.coordinator.useBootstrapLease(wifi) { "established:$it" } is
                AndroidPhysicalUnderlayBootstrapUse.Accepted,
        )
        fixture.ready(revision = 2L, handle = 202L, network = "cellular")

        val failure = assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.coordinator.attachEstablishedVpn(fixture.owner, wifi)
        }

        assertTrue(failure.message.orEmpty().contains("no longer matches"))
        assertEquals("attach-bootstrap-mismatch", fixture.coordinator.snapshot().failure?.stage)
        assertNull(fixture.coordinator.currentRouteLease(fixture.owner))
        assertEquals(1, fixture.registration.unregisterCount)
    }

    @Test
    fun attachFailsClosedWhenInitialUnderlayCannotCommit() {
        val fixture = Fixture()
        fixture.effects.underlayFailure = IllegalStateException("underlay rejected")
        fixture.coordinator.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")
        val bootstrap = fixture.coordinator.awaitBootstrapCandidate(timeoutMs = 0L)

        val failure = assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.coordinator.attachEstablishedVpn(fixture.owner, bootstrap)
        }

        assertTrue(failure.message.orEmpty().contains("did not synchronously commit"))
        assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.FAILED, fixture.coordinator.snapshot().phase)
        assertNull(fixture.coordinator.currentRouteLease(fixture.owner))
        assertTrue(fixture.effects.events.contains("clear"))
        assertEquals(1, fixture.registration.unregisterCount)
    }

    @Test
    fun attachFailsClosedWhenInitialDnsCannotCommit() {
        val fixture = Fixture()
        fixture.effects.dnsFailure = IllegalStateException("DNS rejected")
        fixture.coordinator.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")
        val bootstrap = fixture.coordinator.awaitBootstrapCandidate(timeoutMs = 0L)

        assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.coordinator.attachEstablishedVpn(fixture.owner, bootstrap)
        }

        assertNull(fixture.coordinator.currentRouteLease(fixture.owner))
        assertTrue(fixture.effects.events.contains("underlay:101:wifi"))
        assertTrue(fixture.effects.events.contains("dns:101:192.0.2.53"))
        assertTrue(fixture.effects.events.contains("clear"))
    }

    @Test
    fun attachedAtoBUpdatePublishesOnlyFullyCommittedBRoute() {
        val fixture = Fixture()
        fixture.attachWifi()
        fixture.effects.events.clear()

        fixture.ready(
            revision = 2L,
            handle = 202L,
            network = "cellular",
            dns = listOf("2001:db8::53"),
        )

        val route = fixture.coordinator.currentRouteLease(fixture.owner)
        assertEquals(202L, route?.key?.networkHandle)
        assertEquals("cellular", route?.committed?.network)
        assertEquals(
            listOf("underlay:202:cellular", "dns:202:2001:db8::53"),
            fixture.effects.events,
        )
    }

    @Test
    fun lostCommittedNetworkRevokesRouteAndClearsUnderlayAndDns() {
        val fixture = Fixture()
        fixture.attachWifi()
        fixture.effects.events.clear()

        fixture.invalidated(
            revision = 2L,
            previousHandle = 101L,
            reason = AndroidPhysicalNetworkInvalidationReason.LOST,
        )

        assertNull(fixture.coordinator.currentRouteLease(fixture.owner))
        assertEquals(listOf("clear"), fixture.effects.events)
        val evidence = fixture.coordinator.snapshot().transaction
        assertTrue(evidence?.stable == true)
        assertFalse(evidence?.ready == true)
        assertEquals(
            AndroidUnderlayFailureKind.NETWORK_LOST,
            evidence?.lastFailure?.kind,
        )
    }

    @Test
    fun staleEpochGenerationAndRevisionUpdatesAreRejected() {
        val fixture = Fixture()
        fixture.coordinator.start()
        fixture.publish(
            fixture.readyUpdate(revision = 1L, handle = 101L, network = "wifi"),
            epoch = AndroidVpnPhysicalEpoch(serviceGeneration = 99L, tunGeneration = 5L),
        )
        fixture.publish(
            fixture.readyUpdate(
                revision = 1L,
                handle = 101L,
                network = "wifi",
                ownerGeneration = 99L,
            ),
        )
        fixture.ready(revision = 2L, handle = 202L, network = "cellular")
        fixture.ready(revision = 1L, handle = 101L, network = "stale")

        val evidence = fixture.coordinator.snapshot()
        assertEquals(2L, evidence.lastSourceRevision)
        assertEquals(202L, evidence.latestCandidateKey?.networkHandle)
        assertEquals(1L, evidence.acceptedSourceUpdateCount)
        assertEquals(3L, evidence.rejectedSourceUpdateCount)
    }

    @Test
    fun terminalRegistrationFailureSelfClosesExactlyOnce() {
        val fixture = Fixture()
        fixture.coordinator.start()

        fixture.invalidated(
            revision = 1L,
            previousHandle = null,
            reason = AndroidPhysicalNetworkInvalidationReason.REGISTRATION_FAILED,
        )

        val evidence = fixture.coordinator.snapshot()
        assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.FAILED, evidence.phase)
        assertTrue(evidence.registrationClosed)
        assertFalse(evidence.registrationActive)
        assertEquals(1, fixture.registration.unregisterCount)
        assertTrue(fixture.coordinator.stopAndAwait())
        assertFalse(fixture.coordinator.stopAndAwait())
        assertEquals(1, fixture.registration.unregisterCount)
    }

    @Test
    fun terminalCallbackDuringRegisterMakesStartFailAndClosesRegistration() {
        val fixture = Fixture()
        fixture.registration.onRegister = {
            fixture.invalidated(
                revision = 1L,
                previousHandle = null,
                reason = AndroidPhysicalNetworkInvalidationReason.REGISTRATION_FAILED,
            )
        }

        assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.coordinator.start()
        }

        assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.FAILED, fixture.coordinator.snapshot().phase)
        assertTrue(fixture.coordinator.snapshot().registrationClosed)
        assertEquals(1, fixture.registration.unregisterCount)
    }

    @Test
    fun successfulStopClearsRouteClosesRegistrationAndIsIdempotent() {
        val fixture = Fixture()
        fixture.attachWifi()
        fixture.effects.events.clear()

        assertTrue(fixture.coordinator.stopAndAwait())
        assertFalse(fixture.coordinator.stopAndAwait())

        val evidence = fixture.coordinator.snapshot()
        assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.STOPPED, evidence.phase)
        assertTrue(evidence.registrationClosed)
        assertNull(fixture.coordinator.currentRouteLease(fixture.owner))
        assertEquals(listOf("clear"), fixture.effects.events)
        assertEquals(1, fixture.registration.unregisterCount)
    }

    @Test
    fun routeClearFailureRetainsOwnerAndNextStopRetriesBeforeCompleting() {
        val fixture = Fixture()
        fixture.attachWifi()
        fixture.effects.events.clear()
        fixture.effects.clearResults += Result.failure<Unit>(
            IllegalStateException("first clear failed"),
        )
        fixture.effects.clearResults += Result.success(Unit)

        val first = assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.coordinator.stopAndAwait()
        }

        assertTrue(first.message.orEmpty().contains("physical route clear failed"))
        assertEquals("transaction-stop", fixture.coordinator.snapshot().failure?.stage)
        assertEquals(
            AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING,
            fixture.coordinator.snapshot().phase,
        )
        assertTrue(fixture.coordinator.snapshot().ownerAttached)
        assertNull(fixture.coordinator.currentRouteLease(fixture.owner))
        assertTrue(fixture.coordinator.snapshot().registrationClosed)
        assertEquals(1, fixture.registration.unregisterCount)

        assertTrue(fixture.coordinator.stopAndAwait())
        assertFalse(fixture.coordinator.stopAndAwait())

        assertEquals(
            AndroidPhysicalUnderlayCoordinatorPhase.STOPPED,
            fixture.coordinator.snapshot().phase,
        )
        assertFalse(fixture.coordinator.snapshot().ownerAttached)
        assertEquals(listOf("clear", "clear"), fixture.effects.events)
        assertEquals(1, fixture.registration.unregisterCount)
    }

    @Test
    fun persistentRouteClearFailureRetriesAndNeverClaimsStopped() {
        val fixture = Fixture()
        fixture.attachWifi()
        fixture.effects.events.clear()
        fixture.effects.clearFailure = IllegalStateException("route clear failed")

        repeat(3) {
            assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
                fixture.coordinator.stopAndAwait()
            }
        }

        val evidence = fixture.coordinator.snapshot()
        assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING, evidence.phase)
        assertTrue(evidence.ownerAttached)
        assertTrue(evidence.registrationClosed)
        assertEquals(listOf("clear", "clear", "clear"), fixture.effects.events)
        assertEquals(1, fixture.registration.unregisterCount)
        assertNull(fixture.coordinator.currentRouteLease(fixture.owner))
    }

    @Test
    fun cleanupPendingRejectsSourceStartAndAttachUntilRetrySucceeds() {
        val fixture = Fixture()
        val bootstrap = fixture.attachWifi()
        fixture.effects.events.clear()
        fixture.effects.clearFailure = IllegalStateException("route clear failed")
        assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.coordinator.stopAndAwait()
        }
        val rejectedBefore = fixture.coordinator.snapshot().rejectedSourceUpdateCount

        fixture.ready(revision = 2L, handle = 202L, network = "cellular")

        assertEquals(
            rejectedBefore + 1L,
            fixture.coordinator.snapshot().rejectedSourceUpdateCount,
        )
        assertEquals(listOf("clear"), fixture.effects.events)
        assertFalse(fixture.coordinator.start())
        assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.coordinator.attachEstablishedVpn(fixture.owner, bootstrap)
        }
        assertNull(fixture.coordinator.currentRouteLease(fixture.owner))

        fixture.effects.clearFailure = null
        assertTrue(fixture.coordinator.stopAndAwait())
    }

    @Test
    fun invalidationClearFailureFencesSourceAndStopRetriesExactCleanup() {
        val fixture = Fixture()
        fixture.attachWifi()
        fixture.effects.events.clear()
        fixture.effects.clearResults +=
            Result.failure<Unit>(IllegalStateException("lost clear failed"))
        fixture.effects.clearResults += Result.success(Unit)

        fixture.invalidated(
            revision = 2L,
            previousHandle = 101L,
            reason = AndroidPhysicalNetworkInvalidationReason.LOST,
        )

        val pending = fixture.coordinator.snapshot()
        assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING, pending.phase)
        assertTrue(pending.ownerAttached)
        assertTrue(pending.registrationClosed)
        assertNull(fixture.coordinator.currentRouteLease(fixture.owner))
        assertEquals(listOf("clear"), fixture.effects.events)
        val rejectedBefore = pending.rejectedSourceUpdateCount

        fixture.ready(revision = 3L, handle = 202L, network = "cellular")

        assertEquals(
            rejectedBefore + 1L,
            fixture.coordinator.snapshot().rejectedSourceUpdateCount,
        )
        assertEquals(listOf("clear"), fixture.effects.events)

        assertTrue(fixture.coordinator.stopAndAwait())
        assertEquals(listOf("clear", "clear"), fixture.effects.events)
        assertEquals(
            AndroidPhysicalUnderlayCoordinatorPhase.STOPPED,
            fixture.coordinator.snapshot().phase,
        )
        assertFalse(fixture.coordinator.snapshot().ownerAttached)
    }

    @Test
    fun registrationFailureStaysStickyWhileRouteCleanupStillRetries() {
        val fixture = Fixture()
        fixture.attachWifi()
        fixture.effects.events.clear()
        fixture.effects.clearResults += Result.failure<Unit>(
            IllegalStateException("route clear failed"),
        )
        fixture.effects.clearResults += Result.success(Unit)
        val registrationFailure = IllegalArgumentException("unregister failed")
        fixture.registration.unregisterFailure = registrationFailure

        val failure = assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.coordinator.stopAndAwait()
        }

        assertEquals(listOf(registrationFailure), failure.suppressed.toList())
        assertEquals(1, fixture.registration.unregisterCount)
        assertTrue(fixture.coordinator.snapshot().registrationClosed)
        assertEquals(
            "registration-stop",
            fixture.coordinator.snapshot().registrationCleanupFailure?.stage,
        )
        assertEquals(
            AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING,
            fixture.coordinator.snapshot().phase,
        )

        fixture.registration.unregisterFailure = null
        val retry = assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.coordinator.stopAndAwait()
        }
        assertTrue(retry.message.orEmpty().contains("registration teardown failed"))

        assertEquals(1, fixture.registration.unregisterCount)
        assertEquals(listOf("clear", "clear"), fixture.effects.events)
        assertEquals(
            AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING,
            fixture.coordinator.snapshot().phase,
        )
        assertTrue(fixture.coordinator.snapshot().ownerAttached)
        assertEquals(
            registrationFailure.message,
            fixture.coordinator.snapshot().registrationCleanupFailure?.detail,
        )

        assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.coordinator.stopAndAwait()
        }
        assertEquals(listOf("clear", "clear"), fixture.effects.events)
        assertEquals(1, fixture.registration.unregisterCount)
    }

    @Test
    fun concurrentStopsSerializeCleanupAndOnlyOneCallPerformsSuccessfulStop() {
        val fixture = Fixture()
        fixture.attachWifi()
        fixture.effects.events.clear()
        val clearEntered = CountDownLatch(1)
        val releaseClear = CountDownLatch(1)
        fixture.effects.beforeClear = {
            clearEntered.countDown()
            assertTrue(releaseClear.await(5, TimeUnit.SECONDS))
        }
        val firstResult = AtomicReference<Result<Boolean>>()
        val secondResult = AtomicReference<Result<Boolean>>()

        val first = Thread {
            firstResult.set(runCatching(fixture.coordinator::stopAndAwait))
        }
        val second = Thread {
            secondResult.set(runCatching(fixture.coordinator::stopAndAwait))
        }
        first.start()
        assertTrue(clearEntered.await(5, TimeUnit.SECONDS))
        second.start()
        releaseClear.countDown()
        first.join(5_000L)
        second.join(5_000L)

        assertFalse(first.isAlive)
        assertFalse(second.isAlive)
        assertEquals(
            setOf(true, false),
            setOf(
                firstResult.get().getOrThrow(),
                secondResult.get().getOrThrow(),
            ),
        )
        assertEquals(listOf("clear"), fixture.effects.events)
        assertEquals(1, fixture.registration.unregisterCount)
        assertEquals(
            AndroidPhysicalUnderlayCoordinatorPhase.STOPPED,
            fixture.coordinator.snapshot().phase,
        )
    }

    @Test
    fun missingBootstrapTimesOutWithoutCreatingWorker() {
        val fixture = Fixture()
        fixture.coordinator.start()

        val absent = assertThrows(TimeoutException::class.java) {
            fixture.coordinator.awaitBootstrapCandidate(timeoutMs = 0L)
        }
        assertTrue(absent.message.orEmpty().contains("AWAITING_NETWORK"))
        fixture.invalidated(1L, 101L, AndroidPhysicalNetworkInvalidationReason.DNS_MISSING)
        val missingDns = assertThrows(TimeoutException::class.java) {
            fixture.coordinator.awaitBootstrapCandidate(timeoutMs = 0L)
        }
        assertTrue(missingDns.message.orEmpty().contains("DNS_MISSING"))
        assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.BOOTSTRAP, fixture.coordinator.snapshot().phase)
    }

    @Test
    fun attachedNetworkLossWaitsForAndReturnsTheExactReplacementRoute() {
        val fixture = Fixture(maxBootstrapWaitMs = 1_000L)
        fixture.coordinator.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")
        val bootstrap = fixture.coordinator.awaitBootstrapCandidate(timeoutMs = 0L)
        fixture.coordinator.attachEstablishedVpn(fixture.owner, bootstrap)
        fixture.invalidated(
            revision = 2L,
            previousHandle = 101L,
            reason = AndroidPhysicalNetworkInvalidationReason.LOST,
        )

        val started = CountDownLatch(1)
        val result = AtomicReference<Result<AndroidPhysicalUnderlayCoordinatorEvidence<String>>>()
        val waiter = Thread {
            started.countDown()
            result.set(
                runCatching {
                    fixture.coordinator.awaitAttachedRoute(
                        fixture.owner,
                        timeoutMs = 1_000L,
                    )
                },
            )
        }
        try {
            waiter.start()
            assertTrue(started.await(5, TimeUnit.SECONDS))
            fixture.ready(revision = 3L, handle = 202L, network = "cellular")
            waiter.join(5_000L)

            assertFalse(waiter.isAlive)
            val recovered = checkNotNull(result.get()).getOrThrow()
            assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED, recovered.phase)
            assertTrue(recovered.transaction?.ready == true)
            assertEquals(3L, recovered.transaction?.committedNetworkRevision)
            assertEquals(
                202L,
                fixture.coordinator.currentRouteLease(fixture.owner)?.key?.networkHandle,
            )
        } finally {
            if (waiter.isAlive) {
                fixture.ready(revision = 4L, handle = 303L, network = "recovery")
                waiter.join(5_000L)
            }
            fixture.coordinator.stopAndAwait()
        }
    }

    @Test
    fun attachedNetworkLossWithoutReplacementHonorsItsIndependentHardDeadline() {
        val fixture = Fixture(maxBootstrapWaitMs = 50L)
        fixture.coordinator.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")
        val bootstrap = fixture.coordinator.awaitBootstrapCandidate(timeoutMs = 0L)
        fixture.coordinator.attachEstablishedVpn(fixture.owner, bootstrap)
        fixture.invalidated(
            revision = 2L,
            previousHandle = 101L,
            reason = AndroidPhysicalNetworkInvalidationReason.LOST,
        )

        val startedAt = System.nanoTime()
        val failure = assertThrows(TimeoutException::class.java) {
            fixture.coordinator.awaitAttachedRoute(fixture.owner, timeoutMs = 50L)
        }
        val elapsedMs = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - startedAt)

        assertTrue(failure.message.orEmpty().contains("within 50 ms"))
        assertTrue("elapsed=$elapsedMs", elapsedMs in 1L..<1_000L)
        fixture.coordinator.stopAndAwait()
    }

    @Test
    fun productionBudgetsCoverObservedApi29WifiRevalidationAndNativeStartup() {
        assertEquals(
            40_000L,
            AndroidPhysicalUnderlayCoordinator.DEFAULT_MAX_BOOTSTRAP_WAIT_MS,
        )
        assertEquals(
            120_000L,
            AndroidTunnelTransitionActor.DEFAULT_RUNNING_TIMEOUT_MS,
        )
        assertTrue(
            AndroidTunnelTransitionActor.DEFAULT_RUNNING_TIMEOUT_MS >=
                AndroidPhysicalUnderlayCoordinator.DEFAULT_MAX_BOOTSTRAP_WAIT_MS * 3L,
        )
    }

    private class Fixture(
        private val maxBootstrapWaitMs: Long = 10L,
        routingContextSink: AndroidRoutingNetworkContextPublisher? = null,
        selfHeal: AndroidUnderlaySelfHealCoordinator? = null,
    ) {
        val epoch = AndroidVpnPhysicalEpoch(serviceGeneration = 3L, tunGeneration = 5L)
        val owner = Any()
        val registration = FakeRegistration()
        val effects = RecordingEffects()
        val routeGate = AndroidAppliedRouteLeaseGate<Any, String>()
        val scheduler = RecordingRetryScheduler()
        val coordinator = AndroidPhysicalUnderlayCoordinator(
            physicalEpoch = epoch,
            monitorGeneration = MONITOR_GENERATION,
            registrationFactory = AndroidPhysicalNetworkRegistrationFactory {
                    callbackEpoch, callbackGeneration, callback ->
                assertEquals(epoch, callbackEpoch)
                assertEquals(MONITOR_GENERATION, callbackGeneration)
                registration.publish = callback
                registration
            },
            effects = effects,
            routeLeaseGate = routeGate,
            retryScheduler = scheduler,
            routingContextSink = routingContextSink,
            selfHeal = selfHeal,
            nowMs = { 1_000L },
            monotonicNanos = { 1_000L },
            maxBootstrapWaitMs = maxBootstrapWaitMs,
        )

        fun attachWifi(): AndroidPhysicalUnderlayBootstrapLease<String> {
            coordinator.start()
            ready(revision = 1L, handle = 101L, network = "wifi")
            val bootstrap = coordinator.awaitBootstrapCandidate(timeoutMs = 0L)
            coordinator.attachEstablishedVpn(owner, bootstrap)
            return bootstrap
        }

        fun ready(
            revision: Long,
            handle: Long,
            network: String,
            dns: List<String> = listOf("192.0.2.53"),
        ) {
            publish(readyUpdate(revision, handle, network, dns))
        }

        fun readyUpdate(
            revision: Long,
            handle: Long,
            network: String,
            dns: List<String> = listOf("192.0.2.53"),
            ownerGeneration: Long = MONITOR_GENERATION,
        ) = AndroidPhysicalNetworkReady(
            ownerGeneration = ownerGeneration,
            revision = revision,
            evidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
            network = network,
            networkHandle = handle,
            interfaceName = if (network == "wifi") "wlan0" else "rmnet0",
            interfaceIndex = 1,
            expensive = network != "wifi",
            constrained = false,
            dnsServers = dns,
        )

        fun invalidated(
            revision: Long,
            previousHandle: Long?,
            reason: AndroidPhysicalNetworkInvalidationReason,
        ) {
            publish(
                AndroidPhysicalNetworkInvalidated(
                    ownerGeneration = MONITOR_GENERATION,
                    revision = revision,
                    evidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
                    previousNetworkHandle = previousHandle,
                    candidateNetworkHandle = null,
                    reason = reason,
                ),
            )
        }

        fun publish(
            update: AndroidPhysicalNetworkUpdate<String>,
            epoch: AndroidVpnPhysicalEpoch = this.epoch,
        ) {
            checkNotNull(registration.publish).invoke(
                AndroidPhysicalUnderlaySourceUpdate(
                    physicalEpoch = epoch,
                    update = update,
                ),
            )
        }
    }

    private class FakeRegistration : AndroidPhysicalNetworkRegistrationPort {
        var publish: ((AndroidPhysicalUnderlaySourceUpdate<String>) -> Unit)? = null
        var onRegister: (() -> Unit)? = null
        var unregisterFailure: Throwable? = null
        var registerCount = 0
        var unregisterCount = 0
        var posts = 0
        var canRegister = true
        var wake: (() -> Boolean)? = null

        override fun reobserveOnWake(admit: () -> Boolean, complete: (Boolean) -> Unit): Boolean {
            posts++
            wake = { (admit() && canRegister).also(complete) }
            return true
        }

        override fun register() {
            registerCount += 1
            onRegister?.invoke()
        }

        override fun unregister() {
            unregisterCount += 1
            unregisterFailure?.let { throw it }
        }
    }

    private class RecordingEffects : AndroidUnderlayEffects<String> {
        val events = mutableListOf<String>()
        var underlayFailure: Throwable? = null
        var dnsFailure: Throwable? = null
        var onDns: ((AndroidUnderlayKey) -> Result<Unit>)? = null
        var clearFailure: Throwable? = null
        val clearResults = mutableListOf<Result<Unit>>()
        var beforeClear: (() -> Unit)? = null

        override fun setVpnUnderlay(
            key: AndroidUnderlayKey,
            network: String,
        ): Result<Unit> {
            events += "underlay:${key.networkHandle}:$network"
            return underlayFailure?.let(Result.Companion::failure) ?: Result.success(Unit)
        }

        override fun publishMihomoDns(
            key: AndroidUnderlayKey,
            dnsServers: List<String>,
        ): Result<Unit> {
            events += "dns:${key.networkHandle}:${dnsServers.joinToString(",")}"
            onDns?.let { return it(key) }
            return dnsFailure?.let(Result.Companion::failure) ?: Result.success(Unit)
        }

        override fun clearAppliedRoute(physicalEpoch: AndroidVpnPhysicalEpoch): Result<Unit> {
            beforeClear?.invoke()
            synchronized(this) {
                events += "clear"
                if (clearResults.isNotEmpty()) {
                    return clearResults.removeAt(0)
                }
                return clearFailure?.let(Result.Companion::failure) ?: Result.success(Unit)
            }
        }
    }

    private class RecordingRetryScheduler : AndroidUnderlayRetryScheduler {
        private var pending: (() -> Unit)? = null

        fun runNext() {
            val action = checkNotNull(pending)
            pending = null
            action()
        }

        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidUnderlayRetryCancellation {
            pending = action
            return AndroidUnderlayRetryCancellation { if (pending === action) pending = null }
        }
    }

    private companion object {
        const val MONITOR_GENERATION = 7L
    }
}

package app.netpilot.android

import java.io.FileDescriptor
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnPhysicalUnderlayRuntimeTest {
    @Test
    fun onlyTheCommittedTunsOwnWakeReceiverCanRequestReobservation() {
        val scheduler = AndroidUnderlayRetryScheduler { _, _ -> AndroidUnderlayRetryCancellation {} }
        fun receiver() = AndroidPowerWakeSelfHealCoordinator(
            { 0L }, { 0L }, { false }, scheduler, { null }, { true }, {},
        )
        val f = Fixture(createRecovery = {
            AndroidUnderlaySelfHealCoordinator(
                scheduler, { 0L }, { null }, { true }, {}, powerWake = receiver(),
            )
        })
        f.startReadyAndOpen()
        val originalTun = f.tun.snapshot
        val current = checkNotNull(f.runtime.powerWakeCoordinator())
        f.runtime.requestWakeRecovery(current)
        assertEquals(0, f.registration.reobservations)
        f.invalidate(AndroidPhysicalNetworkInvalidationReason.BLOCKED)
        f.runtime.requestWakeRecovery(receiver())
        assertEquals(0, f.registration.reobservations)
        f.runtime.requestWakeRecovery(current)
        assertEquals(1, f.registration.reobservations)
        assertTrue(f.runtime.snapshot().retainsTunDuringHandoff(originalTun))
        assertFalse(f.runtime.protectSocket(7))
        f.ready(3, 101, "wifi")
        assertTrue(f.runtime.snapshot().readyForTun(originalTun))
        assertTrue(f.runtime.protectSocket(8))
        assertEquals(1, f.tun.establishEvents.size)
        f.runtime.stop()
        f.runtime.requestWakeRecovery(current)
        assertEquals(1, f.registration.reobservations)
    }

    @Test
    fun aCommittedTunRetainsOnlyItsOwnerDuringLossAndRebinding() {
        for (reason in listOf(
            AndroidPhysicalNetworkInvalidationReason.LOST,
            AndroidPhysicalNetworkInvalidationReason.UNVALIDATED,
        )) {
            val fixture = Fixture()
            fixture.startReadyAndOpen()
            val tun = fixture.tun.snapshot
            assertFalse(fixture.runtime.snapshot().retainsTunDuringHandoff(tun))
            fixture.invalidate(reason)
            val offline = fixture.runtime.snapshot()
            assertTrue(offline.retainsTunDuringHandoff(tun))
            assertFalse(offline.readyForTun(tun))
            assertFalse(fixture.runtime.protectSocket(9))
            assertNull(offline.networkHandle)
            assertTrue(offline.dnsServers.isEmpty())
            assertFalse(offline.retainsTunDuringHandoff(tun.copy(tunGeneration = 42L)))
            assertFalse(offline.retainsTunDuringHandoff(tun.copy(pendingTunGeneration = 42L)))
            assertFalse(offline.retainsTunDuringHandoff(tun.copy(closingOwner = tun.owner)))
            assertFalse(offline.retainsTunDuringHandoff(tun.copy(closeAttemptInProgress = true)))
            assertFalse(offline.copy(cleanupPending = true).retainsTunDuringHandoff(tun))
            var duringApply = false
            fixture.effects.beforeDns = {
                val applying = fixture.runtime.snapshot()
                duringApply = applying.retainsTunDuringHandoff(tun)
                assertFalse(applying.readyForTun(tun))
            }
            fixture.ready(3L, 202L, "cellular")
            assertTrue(duringApply)
            val resumed = fixture.runtime.snapshot()
            assertTrue(resumed.readyForTun(tun))
            assertFalse(resumed.retainsTunDuringHandoff(tun))
            assertEquals(offline.physicalEpoch, resumed.physicalEpoch)
            assertEquals(202L, resumed.networkHandle)
            assertTrue(fixture.runtime.protectSocket(10))
            assertEquals(listOf("protect:10:202"), fixture.routeEvents)
            fixture.runtime.stop()
            assertFalse(fixture.runtime.snapshot().retainsTunDuringHandoff(tun))
        }
    }

    @Test
    fun failedRegistrationOrRouteCleanupCannotCoverAConfirmedNetworkLoss() {
        val registration = Fixture()
        registration.startReadyAndOpen()
        registration.invalidate(AndroidPhysicalNetworkInvalidationReason.REGISTRATION_FAILED)
        assertFalse(registration.runtime.snapshot().retainsTunDuringHandoff(registration.tun.snapshot))

        val cleanup = Fixture()
        cleanup.startReadyAndOpen()
        cleanup.effects.clearFailure = IllegalStateException("clear failed")
        cleanup.invalidate(AndroidPhysicalNetworkInvalidationReason.LOST)
        val snapshot = cleanup.runtime.snapshot()
        assertFalse(snapshot.retainsTunDuringHandoff(cleanup.tun.snapshot))
        assertFalse(snapshot.readyForTun(cleanup.tun.snapshot))
        assertFalse(cleanup.runtime.protectSocket(11))
    }

    @Test
    fun startReserveEstablishCommitAndProtectShareOneExactPhysicalEpoch() {
        val fixture = Fixture()
        fixture.runtime.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")

        assertEquals(42, fixture.runtime.openTunAndCommit())

        val snapshot = fixture.runtime.snapshot()
        assertTrue(snapshot.running)
        assertTrue(snapshot.ready)
        assertFalse(snapshot.cleanupPending)
        assertEquals(3L, snapshot.physicalEpoch?.serviceGeneration)
        assertEquals(41L, snapshot.physicalEpoch?.tunGeneration)
        assertEquals(1L, snapshot.monitorGeneration)
        assertEquals(1L, checkNotNull(fixture.registration.ownerGeneration))
        assertEquals(snapshot.physicalEpoch, fixture.registration.physicalEpoch)
        assertEquals(101L, snapshot.networkHandle)
        assertEquals(1L, snapshot.networkRevision)
        assertEquals(1L, snapshot.commitRevision)
        assertEquals(1L, snapshot.routeGateGeneration)
        assertEquals(listOf("192.0.2.53"), snapshot.dnsServers)
        assertTrue(snapshot.readyForTun(fixture.tun.snapshot))
        assertTrue(fixture.runtime.protectSocket(9))
        assertEquals(listOf("41:wifi"), fixture.tun.establishEvents)
        assertEquals(listOf("protect:9:101"), fixture.routeEvents)
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 1L,
                successCount = 1L,
            ),
            fixture.runtime.snapshot().socketRouteTelemetry,
        )
    }

    @Test
    fun physicalHandoffAfterPreparationReacquiresBeforeEstablish() {
        var now = 0L
        val fixture = Fixture(monotonicNanos = { now })
        fixture.runtime.start()
        fixture.ready(1, 101, "wifi")
        lateinit var oldProtector: (Int) -> Boolean
        val bound = mutableListOf<String>()
        fixture.runtime.withBootstrapRoute({}, { network, fd -> bound.add("$fd:$network") }) { dns, protect ->
            oldProtector = protect
            assertEquals(listOf("192.0.2.53"), dns)
            assertTrue(protect(7))
            assertThrows(IllegalStateException::class.java) { fixture.runtime.openTunAndCommit() }
            assertTrue(fixture.tun.establishEvents.isEmpty())
        }
        now += java.util.concurrent.TimeUnit.SECONDS.toNanos(39)
        fixture.ready(2, 202, "cellular")
        assertFalse(oldProtector(8))
        assertEquals(42, fixture.runtime.openTunAndCommit())
        assertEquals(listOf("7:wifi"), bound)
        assertEquals(listOf("41:cellular"), fixture.tun.establishEvents)
        assertEquals(202L, fixture.runtime.snapshot().networkHandle)
        assertFalse(oldProtector(9))
    }

    @Test
    fun supersededBootstrapCannotRenewItsDeadlineOrConsumeTheReservation() {
        var now = 0L
        val fixture = Fixture(monotonicNanos = { now })
        fixture.runtime.start()
        fixture.ready(1, 101, "wifi")
        fixture.runtime.withBootstrapRoute({}, { _, _ -> true }) { _, _ -> }
        now += java.util.concurrent.TimeUnit.SECONDS.toNanos(41)
        fixture.ready(2, 202, "cellular")
        assertThrows(java.util.concurrent.TimeoutException::class.java) { fixture.runtime.openTunAndCommit() }
        assertTrue(fixture.tun.establishEvents.isEmpty())
        assertTrue(fixture.tun.snapshot.isFullyReleased())
    }

    @Test
    fun socketRouteTelemetryIsScopedToOnePhysicalRuntimeAndGate() {
        val fixture = Fixture()
        fixture.runtime.start()

        assertFalse(fixture.runtime.protectSocket(8))
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 1L,
                staleLeaseRejectedCount = 1L,
            ),
            fixture.runtime.snapshot().socketRouteTelemetry,
        )

        fixture.ready(revision = 1L, handle = 101L, network = "wifi")
        fixture.runtime.openTunAndCommit()
        assertTrue(fixture.runtime.protectSocket(9))
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 2L,
                successCount = 1L,
                staleLeaseRejectedCount = 1L,
            ),
            fixture.runtime.snapshot().socketRouteTelemetry,
        )

        fixture.runtime.stop()
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 2L,
                successCount = 1L,
                staleLeaseRejectedCount = 1L,
            ),
            fixture.runtime.snapshot().socketRouteTelemetry,
        )
        fixture.tun.closeCurrent()
        fixture.runtime.start()
        fixture.ready(revision = 1L, handle = 202L, network = "cellular")
        fixture.runtime.openTunAndCommit()

        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY,
            fixture.runtime.snapshot().socketRouteTelemetry,
        )
        assertTrue(fixture.runtime.protectSocket(10))
        assertEquals(
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY.copy(
                totalAttemptCount = 1L,
                successCount = 1L,
            ),
            fixture.runtime.snapshot().socketRouteTelemetry,
        )
    }

    @Test
    fun readyForTunRejectsAClosingDescriptorReceipt() {
        val fixture = Fixture()
        fixture.startReadyAndOpen()
        val runtime = fixture.runtime.snapshot()
        val tun = fixture.tun.snapshot

        assertFalse(
            runtime.readyForTun(
                tun.copy(
                    closingOwner = checkNotNull(tun.owner),
                    closingTunGeneration = checkNotNull(tun.tunGeneration),
                ),
            ),
        )
        assertFalse(
            runtime.readyForTun(
                tun.copy(
                    closingOwner = checkNotNull(tun.owner),
                    closingTunGeneration = checkNotNull(tun.tunGeneration),
                    closeAttemptInProgress = true,
                ),
            ),
        )
    }

    @Test
    fun duplicateOpenAfterCommitIsRejectedWithoutRetiringOrClosingCommittedTun() {
        val fixture = Fixture()
        fixture.startReadyAndOpen()
        val before = fixture.runtime.snapshot()

        val failure = assertThrows(IllegalStateException::class.java) {
            fixture.runtime.openTunAndCommit()
        }

        assertTrue(failure.message.orEmpty().contains("already committed"))
        assertEquals(before, fixture.runtime.snapshot())
        assertTrue(fixture.tun.snapshot.open)
        assertEquals(0, fixture.tun.closeAttempts)
        assertEquals(0, fixture.tun.closeCount)
        assertEquals(0, fixture.registration.unregisterCount)
        assertTrue(fixture.runtime.protectSocket(12))
    }

    @Test
    fun reentrantOpenWhileFirstAttemptIsOpeningCannotRetireFirstAttempt() {
        val fixture = Fixture()
        var duplicateFailure: Throwable? = null
        fixture.tun.beforeEstablish = {
            duplicateFailure = assertThrows(IllegalStateException::class.java) {
                fixture.runtime.openTunAndCommit()
            }
        }
        fixture.runtime.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")

        assertEquals(42, fixture.runtime.openTunAndCommit())

        assertTrue(duplicateFailure?.message.orEmpty().contains("already in progress"))
        assertTrue(fixture.runtime.snapshot().ready)
        assertTrue(fixture.tun.snapshot.open)
        assertEquals(0, fixture.tun.closeAttempts)
        assertEquals(0, fixture.registration.unregisterCount)
    }

    @Test
    fun stopRevokesRouteBeforePublishingInactiveSnapshot() {
        val fixture = Fixture()
        fixture.startReadyAndOpen()
        fixture.effects.events.clear()

        fixture.runtime.stop()

        val snapshot = fixture.runtime.snapshot()
        assertFalse(snapshot.running)
        assertFalse(snapshot.ready)
        assertFalse(snapshot.cleanupPending)
        assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.STOPPED, snapshot.coordinatorPhase)
        assertFalse(fixture.runtime.protectSocket(10))
        assertEquals(listOf("clear"), fixture.effects.events)
        assertEquals(1, fixture.registration.unregisterCount)
        // TUN closure remains the durable exact-owner controller's separate responsibility.
        assertTrue(fixture.tun.snapshot.open)
    }

    @Test
    fun stopAfterFailedNativeStartClearsDnsAndRegistrationForClosedExactTun() {
        val frameworkRoutes = mutableListOf<List<String>?>()
        val dnsPublications = mutableListOf<String>()
        var dnsClearFails = true
        val tun = FakeTun()
        val fixture = Fixture(tun = tun, underlayEffects = AndroidVpnMihomoUnderlayEffects(
            platformRouteReleased = { epoch -> tun.snapshot.confirmsClosed(epoch.tunGeneration) },
            setUnderlyingNetworks = { networks ->
                frameworkRoutes += networks
                networks != null
            },
            updateSystemDns = { servers ->
                dnsPublications += servers
                check(servers.isNotEmpty() || !dnsClearFails) { "DNS clear failed" }
            },
        ))
        fixture.startReadyAndOpen()
        // Mihomo's failed Start first releases its exact descriptor, then stops the network monitor.
        assertTrue(fixture.tun.close(REF))

        val failure = assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.runtime.stop()
        }

        assertTrue(failure.message.orEmpty().contains("DNS clear failed"))
        assertTrue(fixture.runtime.snapshot().cleanupPending)
        assertEquals(1, fixture.registration.unregisterCount)
        assertFalse(fixture.runtime.protectSocket(10))

        dnsClearFails = false
        fixture.runtime.stop()

        assertEquals(listOf(listOf("wifi")), frameworkRoutes)
        assertEquals(listOf("192.0.2.53", "", ""), dnsPublications)
        assertEquals(1, fixture.registration.unregisterCount)
        assertFalse(fixture.runtime.snapshot().cleanupPending)
        assertFalse(fixture.runtime.snapshot().running)
    }

    @Test
    fun liveUncertainOrReplacementTunStillRequiresFrameworkReset() {
        val varyTun: List<(FakeTun) -> Unit> = listOf(
            {},
            { tun ->
                tun.snapshot = tun.snapshot.copy(closingOwner = REF, closingTunGeneration = 41L)
            },
            { tun ->
                assertTrue(tun.close(REF))
                tun.reserve()
            },
            { tun ->
                assertTrue(tun.close(REF))
                tun.replaceCurrent(FOREIGN_REF, 42L)
                assertTrue(tun.close(FOREIGN_REF))
            },
        )
        varyTun.forEach { vary ->
            val frameworkRoutes = mutableListOf<List<String>?>()
            val dnsPublications = mutableListOf<String>()
            val tun = FakeTun()
            val fixture = Fixture(tun = tun, underlayEffects = AndroidVpnMihomoUnderlayEffects(
                platformRouteReleased = { epoch -> tun.snapshot.confirmsClosed(epoch.tunGeneration) },
                setUnderlyingNetworks = { networks ->
                    frameworkRoutes += networks
                    networks != null
                },
                updateSystemDns = dnsPublications::add,
            ))
            fixture.startReadyAndOpen()
            vary(fixture.tun)

            val failure = assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
                fixture.runtime.stop()
            }

            assertTrue(failure.message.orEmpty().contains("VpnService rejected underlay reset"))
            assertEquals(listOf(listOf("wifi"), null), frameworkRoutes)
            assertEquals(listOf("192.0.2.53", ""), dnsPublications)
            assertEquals(1, fixture.registration.unregisterCount)
            assertTrue(fixture.runtime.snapshot().cleanupPending)
            assertFalse(fixture.runtime.protectSocket(10))
        }
    }

    @Test
    fun establishFailureCancelsReservationAndStopsRegistrationWithoutTunCleanup() {
        val fixture = Fixture()
        val establishFailure = IllegalStateException("establish failed")
        fixture.tun.establishFailure = establishFailure
        fixture.runtime.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")

        assertSame(
            establishFailure,
            assertThrows(IllegalStateException::class.java) {
                fixture.runtime.openTunAndCommit()
            },
        )

        assertNull(fixture.tun.pending)
        assertFalse(fixture.tun.snapshot.open)
        assertEquals(0, fixture.tun.closeCount)
        assertFalse(fixture.runtime.snapshot().running)
        assertEquals(1, fixture.registration.unregisterCount)
    }

    @Test
    fun commitFailureClosesEstablishedTunAndLeavesNoSocketRoute() {
        val fixture = Fixture()
        fixture.effects.dnsFailure = IllegalStateException("DNS failed")
        fixture.runtime.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")

        assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.runtime.openTunAndCommit()
        }

        assertFalse(fixture.tun.snapshot.open)
        assertEquals(1, fixture.tun.closeCount)
        assertFalse(fixture.runtime.protectSocket(11))
        assertFalse(fixture.runtime.snapshot().ready)
        assertEquals(1, fixture.registration.unregisterCount)
    }

    @Test
    fun failedDescriptorCloseRetainsExactReceiptAndRepeatedStopRetriesIt() {
        val fixture = Fixture()
        fixture.effects.dnsFailure = IllegalStateException("DNS failed")
        fixture.tun.closeFailuresRemaining = 1
        fixture.runtime.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")

        assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.runtime.openTunAndCommit()
        }

        val pending = fixture.tun.snapshot
        assertTrue(pending.open)
        assertEquals(REF, pending.closingOwner)
        assertEquals(41L, pending.closingTunGeneration)
        assertFalse(pending.closeAttemptInProgress)
        assertTrue(fixture.runtime.snapshot().cleanupPending)

        fixture.runtime.stop()

        assertFalse(fixture.tun.snapshot.open)
        assertNull(fixture.tun.snapshot.closingOwner)
        assertNull(fixture.tun.snapshot.closingTunGeneration)
        assertEquals(2, fixture.tun.closeAttempts)
        assertFalse(fixture.runtime.snapshot().cleanupPending)
    }

    @Test
    fun mismatchedEstablishedTunGenerationFailsClosedWithoutClosingUnprovenOwner() {
        val fixture = Fixture()
        fixture.tun.reportedGenerationOffset = 1L
        fixture.runtime.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")

        val failure = assertThrows(IllegalStateException::class.java) {
            fixture.runtime.openTunAndCommit()
        }

        assertTrue(failure.message.orEmpty().contains("does not match"))
        assertTrue(fixture.tun.snapshot.open)
        assertEquals(0, fixture.tun.closeAttempts)
        assertEquals(0, fixture.tun.closeCount)
        assertFalse(fixture.runtime.snapshot().ready)
        assertTrue(fixture.runtime.snapshot().running)
        assertTrue(fixture.runtime.snapshot().cleanupPending)
        assertTrue(
            failure.suppressed.any {
                it.message.orEmpty().contains("no exact owner-and-generation cleanup proof")
            },
        )

        // Once an external exact observer restores the missing generation proof, the retained
        // cleanup owner can close the descriptor and finish retirement.
        fixture.tun.replaceCurrent(owner = REF, tunGeneration = 41L)
        fixture.runtime.stop()
        assertFalse(fixture.tun.snapshot.open)
        assertFalse(fixture.runtime.snapshot().cleanupPending)
    }

    @Test
    fun failedCommitDoesNotCloseTunReplacedAfterExactEstablishProof() {
        val fixture = Fixture()
        fixture.effects.beforeDns = {
            fixture.tun.replaceCurrent(
                owner = FOREIGN_REF,
                tunGeneration = 99L,
            )
        }
        fixture.effects.dnsFailure = IllegalStateException("DNS failed")
        fixture.runtime.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")

        val failure = assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.runtime.openTunAndCommit()
        }

        assertEquals(FOREIGN_REF, fixture.tun.snapshot.owner)
        assertEquals(99L, fixture.tun.snapshot.tunGeneration)
        assertTrue(fixture.tun.snapshot.open)
        assertEquals(0, fixture.tun.closeAttempts)
        assertTrue(
            failure.suppressed.any {
                it.message.orEmpty().contains("refused to close a replacement")
            },
        )
    }

    @Test
    fun clearFailurePropagatesFromRuntimeStop() {
        val fixture = Fixture()
        fixture.startReadyAndOpen()
        fixture.effects.clearFailure = IllegalStateException("clear failed")

        val failure = assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.runtime.stop()
        }

        assertTrue(failure.message.orEmpty().contains("physical route clear failed"))
        assertTrue(fixture.runtime.snapshot().running)
        assertTrue(fixture.runtime.snapshot().cleanupPending)
        assertEquals(
            AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING,
            fixture.runtime.snapshot().coordinatorPhase,
        )
        assertFalse(fixture.runtime.snapshot().ready)
        assertTrue(fixture.tun.snapshot.open)
    }

    @Test
    fun failedClearRetainsCleanupOwnerAndRepeatedStopMustFinishBeforeRestart() {
        val fixture = Fixture()
        fixture.startReadyAndOpen()
        fixture.effects.events.clear()
        fixture.effects.clearFailuresRemaining = 1

        assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) {
            fixture.runtime.stop()
        }
        assertTrue(fixture.runtime.snapshot().running)
        assertTrue(fixture.runtime.snapshot().cleanupPending)
        assertEquals(
            AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING,
            fixture.runtime.snapshot().coordinatorPhase,
        )
        fixture.tun.closeCurrent()

        val prematureRestart = assertThrows(IllegalStateException::class.java) {
            fixture.runtime.start()
        }
        assertTrue(prematureRestart.message.orEmpty().contains("cleanup is still pending"))

        fixture.runtime.stop()

        assertEquals(listOf("clear", "clear"), fixture.effects.events)
        assertFalse(fixture.runtime.snapshot().running)
        assertFalse(fixture.runtime.snapshot().cleanupPending)
        assertEquals(
            AndroidPhysicalUnderlayCoordinatorPhase.STOPPED,
            fixture.runtime.snapshot().coordinatorPhase,
        )
        fixture.runtime.start()
        assertEquals(42L, fixture.runtime.snapshot().physicalEpoch?.tunGeneration)
        assertEquals(2L, fixture.runtime.snapshot().monitorGeneration)
        fixture.runtime.stop()
    }

    @Test
    fun failedCancellationOfUnconsumedReservationBlocksStartUntilStopRetriesIt() {
        val fixture = Fixture()
        fixture.runtime.start()
        fixture.tun.cancelFailuresRemaining = 1

        val failure = assertThrows(IllegalStateException::class.java) {
            fixture.runtime.stop()
        }

        assertTrue(failure.message.orEmpty().contains("unconsumed"))
        assertEquals(41L, fixture.tun.pending?.tunGeneration)
        assertTrue(fixture.runtime.snapshot().running)
        assertTrue(fixture.runtime.snapshot().cleanupPending)
        assertThrows(IllegalStateException::class.java) {
            fixture.runtime.start()
        }

        fixture.runtime.stop()

        assertNull(fixture.tun.pending)
        assertFalse(fixture.runtime.snapshot().running)
        assertFalse(fixture.runtime.snapshot().cleanupPending)
        fixture.runtime.start()
        assertEquals(42L, fixture.runtime.snapshot().physicalEpoch?.tunGeneration)
        assertEquals(2L, fixture.runtime.snapshot().monitorGeneration)
        fixture.runtime.stop()
    }

    @Test
    fun restartBeforeDurableControllerClosesPreviousTunIsRejectedWithoutReservation() {
        val fixture = Fixture()
        fixture.startReadyAndOpen()
        fixture.runtime.stop()
        val lastReservation = fixture.tun.lastReservationGeneration

        val failure = assertThrows(IllegalStateException::class.java) {
            fixture.runtime.start()
        }

        assertTrue(failure.message.orEmpty().contains("previous TUN is closed"))
        assertEquals(lastReservation, fixture.tun.lastReservationGeneration)
        assertNull(fixture.tun.pending)
        assertTrue(fixture.tun.snapshot.open)
        assertFalse(fixture.runtime.snapshot().running)
    }

    @Test
    fun startRejectsAClosedSnapshotThatStillRetainsAnExactCloseReceipt() {
        val fixture = Fixture()
        fixture.tun.snapshot = fixture.tun.snapshot.copy(
            open = false,
            owner = null,
            tunGeneration = null,
            closingOwner = REF,
            closingTunGeneration = 40L,
        )

        val failure = assertThrows(IllegalStateException::class.java) {
            fixture.runtime.start()
        }

        assertTrue(failure.message.orEmpty().contains("close receipt is cleared"))
        assertEquals(40L, fixture.tun.lastReservationGeneration)
        assertNull(fixture.tun.pending)
    }

    @Test
    fun failedPreEstablishAttemptCanStartAgainWithFreshGeneration() {
        val fixture = Fixture()
        fixture.tun.establishFailure = IllegalStateException("establish failed")
        fixture.runtime.start()
        fixture.ready(revision = 1L, handle = 101L, network = "wifi")
        assertThrows(IllegalStateException::class.java) {
            fixture.runtime.openTunAndCommit()
        }
        fixture.tun.establishFailure = null

        fixture.runtime.start()
        fixture.ready(revision = 1L, handle = 202L, network = "cellular")
        assertEquals(42, fixture.runtime.openTunAndCommit())

        assertEquals(42L, fixture.runtime.snapshot().physicalEpoch?.tunGeneration)
        assertEquals(2L, fixture.runtime.snapshot().monitorGeneration)
        assertEquals(listOf("42:cellular"), fixture.tun.establishEvents)
    }

    @Test
    fun laterStartUsesNewMonitorAndConsumedTunGeneration() {
        val fixture = Fixture()
        fixture.startReadyAndOpen()
        fixture.runtime.stop()
        fixture.tun.closeCurrent()

        fixture.runtime.start()
        fixture.ready(revision = 1L, handle = 202L, network = "cellular")
        fixture.runtime.openTunAndCommit()

        val snapshot = fixture.runtime.snapshot()
        assertEquals(2L, snapshot.monitorGeneration)
        assertEquals(42L, snapshot.physicalEpoch?.tunGeneration)
        assertEquals(202L, snapshot.networkHandle)
    }

    @Test
    fun replacementRuntimePublishesFreshNetworkIdentityAndRejectsOldOwnerCallbacks() {
        // Cover replacement both while the old projection remains and after an actual loss
        // cleared it. New Service-local callback revisions start at one in either case.
        for (loseOldNetwork in listOf(false, true)) {
            AndroidRoutingNetworkContextAuthority.resetForTest()
            val allocator = AndroidPhysicalNetworkGenerationAllocator()
            val tun = FakeTun()
            val old = Fixture(
                serviceGeneration = 3L,
                tun = tun,
                allocateMonitorGeneration = allocator::next,
                routingContextSink = AndroidRoutingNetworkContextAuthority,
            )
            val replacement = Fixture(
                serviceGeneration = 4L,
                tun = tun,
                allocateMonitorGeneration = allocator::next,
                routingContextSink = AndroidRoutingNetworkContextAuthority,
            )
            try {
                old.runtime.start()
                val oldReady = old.ready(revision = 1L, handle = 101L, network = "wifi")
                old.runtime.openTunAndCommit()
                val oldContext = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
                val oldLostUpdate = AndroidPhysicalNetworkInvalidated(
                    ownerGeneration = oldReady.update.ownerGeneration,
                    revision = 2L,
                    evidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
                    previousNetworkHandle = 101L,
                    candidateNetworkHandle = null,
                    reason = AndroidPhysicalNetworkInvalidationReason.LOST,
                )
                val oldLost = AndroidPhysicalUnderlaySourceUpdate<String>(
                    physicalEpoch = oldReady.physicalEpoch,
                    update = oldLostUpdate,
                )
                if (loseOldNetwork) {
                    checkNotNull(old.registration.publish).invoke(oldLost)
                    assertNull(AndroidRoutingNetworkContextAuthority.snapshot())
                }
                old.runtime.stop()
                assertNull(AndroidRoutingNetworkContextAuthority.snapshot())
                tun.closeCurrent()

                replacement.runtime.start()
                replacement.ready(revision = 1L, handle = 101L, network = "wifi")
                replacement.runtime.openTunAndCommit()
                val fresh = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())

                assertEquals(1L, oldContext.androidNetworkGeneration)
                assertEquals(2L, fresh.androidNetworkGeneration)
                assertEquals(oldContext.copy(androidNetworkGeneration = 2L), fresh)
                assertFalse(oldContext.toProto() == fresh.toProto())
                assertEquals(4L, replacement.runtime.snapshot().physicalEpoch?.serviceGeneration)
                assertEquals(42L, replacement.runtime.snapshot().physicalEpoch?.tunGeneration)
                assertTrue(replacement.runtime.snapshot().readyForTun(tun.snapshot))

                // Exercise the process authority directly as well as the retired coordinator's
                // own callback fence: even arbitrarily high old revisions cannot take ownership.
                val staleReady = oldReady.copy(
                    update = (oldReady.update as AndroidPhysicalNetworkReady<String>).copy(revision = 99L),
                )
                val staleLost = oldLost.copy(update = oldLostUpdate.copy(revision = 100L))
                AndroidRoutingNetworkContextAuthority.publish(staleReady)
                AndroidRoutingNetworkContextAuthority.publish(staleLost)
                checkNotNull(old.registration.publish).invoke(staleReady)
                checkNotNull(old.registration.publish).invoke(staleLost)
                assertEquals(fresh, AndroidRoutingNetworkContextAuthority.snapshot())
                assertTrue(replacement.runtime.protectSocket(9))
            } finally {
                old.runtime.stop()
                replacement.runtime.stop()
                tun.closeCurrent()
                AndroidRoutingNetworkContextAuthority.resetForTest()
            }
        }
    }

    @Test
    fun allocationFailureDoesNotConsumeTunOrStartRegistration() {
        val allocationFailure = IllegalStateException("allocator unavailable")
        val fixture = Fixture(allocateMonitorGeneration = { throw allocationFailure })

        assertSame(
            allocationFailure,
            assertThrows(IllegalStateException::class.java) { fixture.runtime.start() },
        )

        assertEquals(40L, fixture.tun.lastReservationGeneration)
        assertNull(fixture.tun.pending)
        assertEquals(0, fixture.registration.registerCount)
        assertNull(fixture.registration.physicalEpoch)
        assertEquals(AndroidVpnPhysicalUnderlayRuntimeSnapshot.EMPTY, fixture.runtime.snapshot())
        assertTrue(fixture.effects.events.isEmpty())
    }

    @Test
    fun nonMonotonicAllocationCannotReserveReplacementTun() {
        for (invalidGeneration in listOf(-1L, 0L, 1L)) {
            var allocatedGeneration = 1L
            val fixture = Fixture(allocateMonitorGeneration = { allocatedGeneration })
            fixture.runtime.start()
            fixture.runtime.stop()
            val before = fixture.runtime.snapshot()
            allocatedGeneration = invalidGeneration

            val failure = assertThrows(IllegalStateException::class.java) { fixture.runtime.start() }

            assertTrue(failure.message.orEmpty().contains("generation must advance"))
            assertEquals(41L, fixture.tun.lastReservationGeneration)
            assertNull(fixture.tun.pending)
            assertEquals(1, fixture.registration.registerCount)
            assertEquals(before, fixture.runtime.snapshot())
        }
    }

    @Test
    fun exhaustedAllocatorFailsBeforeReplacementTunReservation() {
        val allocator = AndroidPhysicalNetworkGenerationAllocator(Long.MAX_VALUE - 1L)
        val fixture = Fixture(allocateMonitorGeneration = allocator::next)
        fixture.runtime.start()
        assertEquals(Long.MAX_VALUE, fixture.registration.ownerGeneration)
        fixture.runtime.stop()
        val before = fixture.runtime.snapshot()

        val failure = assertThrows(IllegalStateException::class.java) { fixture.runtime.start() }

        assertTrue(failure.message.orEmpty().contains("generation exhausted"))
        assertEquals(41L, fixture.tun.lastReservationGeneration)
        assertNull(fixture.tun.pending)
        assertEquals(1, fixture.registration.registerCount)
        assertEquals(before, fixture.runtime.snapshot())
    }

    @Test
    fun failedSocketAdapterConstructionConsumesIdentityButNotTunReservation() {
        val fixture = Fixture()
        val adapterFailure = IllegalStateException("socket adapter unavailable")
        fixture.socketProtectorFailure = adapterFailure
        assertSame(
            adapterFailure,
            assertThrows(IllegalStateException::class.java) { fixture.runtime.start() },
        )
        assertEquals(40L, fixture.tun.lastReservationGeneration)
        assertNull(fixture.tun.pending)
        assertEquals(0, fixture.registration.registerCount)

        fixture.socketProtectorFailure = null
        fixture.runtime.start()
        assertEquals(2L, fixture.registration.ownerGeneration)
        assertEquals(41L, fixture.tun.pending?.tunGeneration)
        fixture.runtime.stop()
        assertNull(fixture.tun.pending)
    }

    @Test
    fun registrationFailureRetainsCleanupFencesAndRetryUsesFreshIdentity() {
        val fixture = Fixture()
        fixture.registration.registerFailure = IllegalStateException("registration unavailable")

        assertThrows(AndroidPhysicalUnderlayCoordinatorException::class.java) { fixture.runtime.start() }

        assertEquals(1L, fixture.registration.ownerGeneration)
        assertNull(fixture.tun.pending)
        assertEquals(1, fixture.registration.unregisterCount)
        assertFalse(fixture.runtime.snapshot().running)
        assertFalse(fixture.runtime.snapshot().cleanupPending)

        fixture.registration.registerFailure = null
        fixture.runtime.start()
        assertEquals(2L, fixture.registration.ownerGeneration)
        assertEquals(42L, fixture.tun.pending?.tunGeneration)
        fixture.runtime.stop()
        assertNull(fixture.tun.pending)
    }

    private class Fixture(
        val monotonicNanos: () -> Long = System::nanoTime,
        serviceGeneration: Long = 3L,
        val tun: FakeTun = FakeTun(),
        allocateMonitorGeneration: () -> Long = AndroidPhysicalNetworkGenerationAllocator()::next,
        routingContextSink: AndroidRoutingNetworkContextPublisher? = null,
        underlayEffects: AndroidUnderlayEffects<String>? = null,
        createRecovery: () -> AndroidUnderlaySelfHealCoordinator? = { null },
    ) {
        val registration = FakeRegistration()
        val effects = RecordingEffects()
        val routeEvents = mutableListOf<String>()
        var socketProtectorFailure: Throwable? = null
        val runtime = AndroidVpnPhysicalUnderlayRuntime(
            serviceGeneration = { serviceGeneration },
            reserveTunGeneration = tun::reserve,
            cancelTunGeneration = tun::cancel,
            establishTun = tun::establish,
            tunSnapshot = { tun.snapshot },
            closeTunOwner = tun::close,
            registrationFactory = AndroidPhysicalNetworkRegistrationFactory {
                    physicalEpoch, ownerGeneration, publish ->
                registration.physicalEpoch = physicalEpoch
                registration.ownerGeneration = ownerGeneration
                registration.publish = publish
                registration
            },
            effects = underlayEffects ?: effects,
            createSelfHeal = createRecovery,
            retryScheduler = AndroidUnderlayRetryScheduler { _, _ ->
                AndroidUnderlayRetryCancellation {}
            },
            routingContextSink = routingContextSink,
            allocateMonitorGeneration = allocateMonitorGeneration,
            monotonicNanos = monotonicNanos,
            createSocketProtector = { gate, owner ->
                socketProtectorFailure?.let { throw it }
                AndroidExactSocketRouteBinder(
                    leaseGate = gate,
                    protectSocket = { fd ->
                        gate.currentLease(owner)?.let { route ->
                            routeEvents += "protect:$fd:${route.key.networkHandle}"
                            true
                        } ?: false
                    },
                    duplicateSocket = {
                        object : AndroidDuplicatedSocketDescriptor {
                            override val fileDescriptor = FileDescriptor()

                            override fun close() = Unit
                        }
                    },
                    bindSocket = { _, _ -> Unit },
                ).protectorForOwner(owner)
            },
        )

        fun invalidate(reason: AndroidPhysicalNetworkInvalidationReason) {
            checkNotNull(registration.publish).invoke(
                AndroidPhysicalUnderlaySourceUpdate(
                    physicalEpoch = checkNotNull(registration.physicalEpoch),
                    update = AndroidPhysicalNetworkInvalidated(
                        ownerGeneration = checkNotNull(registration.ownerGeneration),
                        revision = 2L,
                        evidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
                        previousNetworkHandle = 101L,
                        candidateNetworkHandle = null,
                        reason = reason,
                    ),
                ),
            )
        }

        fun startReadyAndOpen() {
            runtime.start()
            ready(revision = 1L, handle = 101L, network = "wifi")
            runtime.openTunAndCommit()
        }

        fun ready(
            revision: Long,
            handle: Long,
            network: String,
        ): AndroidPhysicalUnderlaySourceUpdate<String> {
            val physicalEpoch = checkNotNull(registration.physicalEpoch) {
                "registration physical epoch was not captured"
            }
            val ownerGeneration = checkNotNull(registration.ownerGeneration) {
                "registration owner generation was not captured"
            }
            return AndroidPhysicalUnderlaySourceUpdate(
                physicalEpoch = physicalEpoch,
                update = AndroidPhysicalNetworkReady(
                    ownerGeneration = ownerGeneration,
                    revision = revision,
                    evidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
                    network = network,
                    networkHandle = handle,
                    interfaceName = if (network == "wifi") "wlan0" else "rmnet0",
                    interfaceIndex = 1,
                    expensive = network != "wifi",
                    constrained = false,
                    dnsServers = listOf("192.0.2.53"),
                ),
            ).also { checkNotNull(registration.publish).invoke(it) }
        }
    }

    private class FakeRegistration : AndroidPhysicalNetworkRegistrationPort {
        var publish: ((AndroidPhysicalUnderlaySourceUpdate<String>) -> Unit)? = null
        var physicalEpoch: AndroidVpnPhysicalEpoch? = null
        var ownerGeneration: Long? = null
        var unregisterCount = 0
        var registerCount = 0
        var registerFailure: Throwable? = null
        var reobservations = 0

        override fun reobserveOnWake(admit: () -> Boolean, complete: (Boolean) -> Unit): Boolean {
            val accepted = admit()
            if (accepted) reobservations++
            complete(accepted)
            return true
        }

        override fun register() {
            registerCount += 1
            registerFailure?.let { throw it }
        }

        override fun unregister() {
            unregisterCount += 1
        }
    }

    private class FakeTun {
        var snapshot = AndroidVpnTunResourceSnapshot(
            open = false,
            owner = null,
            selfExcluded = false,
            lastTunGeneration = 40L,
        )
        var pending: AndroidVpnTunGenerationReservation? = null
        var lastReservationGeneration = 40L
        var closeAttempts = 0
        var closeCount = 0
        var establishFailure: Throwable? = null
        var reportedGenerationOffset = 0L
        var cancelFailuresRemaining = 0
        var closeFailuresRemaining = 0
        var beforeEstablish: (() -> Unit)? = null
        val establishEvents = mutableListOf<String>()

        fun reserve(): AndroidVpnTunGenerationReservation {
            check(pending == null)
            lastReservationGeneration += 1L
            return AndroidVpnTunGenerationReservation(lastReservationGeneration).also {
                pending = it
                snapshot = snapshot.copy(
                    lastTunGeneration = lastReservationGeneration,
                    pendingTunGeneration = lastReservationGeneration,
                )
            }
        }

        fun cancel(reservation: AndroidVpnTunGenerationReservation): Boolean {
            if (pending !== reservation) return false
            if (cancelFailuresRemaining > 0) {
                cancelFailuresRemaining -= 1
                return false
            }
            pending = null
            snapshot = snapshot.copy(pendingTunGeneration = null)
            return true
        }

        fun establish(
            reservation: AndroidVpnTunGenerationReservation,
            network: String,
        ): Int {
            beforeEstablish?.also { beforeEstablish = null }?.invoke()
            establishFailure?.let { throw it }
            check(pending === reservation)
            establishEvents += "${reservation.tunGeneration}:$network"
            pending = null
            snapshot = AndroidVpnTunResourceSnapshot(
                open = true,
                owner = REF,
                selfExcluded = false,
                tunGeneration = reservation.tunGeneration + reportedGenerationOffset,
                lastTunGeneration = reservation.tunGeneration,
                pendingTunGeneration = null,
            )
            return 42
        }

        fun close(owner: AndroidTunnelSessionRef): Boolean {
            closeAttempts += 1
            if (snapshot.owner != owner) return false
            if (closeFailuresRemaining > 0) {
                closeFailuresRemaining -= 1
                snapshot = snapshot.copy(
                    closingOwner = owner,
                    closingTunGeneration = snapshot.tunGeneration,
                    closeAttemptInProgress = false,
                )
                return false
            }
            closeCount += 1
            closeCurrent()
            return true
        }

        fun replaceCurrent(
            owner: AndroidTunnelSessionRef,
            tunGeneration: Long,
        ) {
            snapshot = snapshot.copy(
                open = true,
                owner = owner,
                tunGeneration = tunGeneration,
                lastTunGeneration = maxOf(snapshot.lastTunGeneration, tunGeneration),
                pendingTunGeneration = null,
            )
        }

        fun closeCurrent() {
            snapshot = snapshot.copy(
                lastClosedTunGeneration = snapshot.tunGeneration,
                open = false,
                owner = null,
                selfExcluded = false,
                tunGeneration = null,
                closingOwner = null,
                closingTunGeneration = null,
                closeAttemptInProgress = false,
            )
        }
    }

    private class RecordingEffects : AndroidUnderlayEffects<String> {
        val events = mutableListOf<String>()
        var dnsFailure: Throwable? = null
        var clearFailure: Throwable? = null
        var clearFailuresRemaining = 0
        var beforeDns: (() -> Unit)? = null

        override fun setVpnUnderlay(
            key: AndroidUnderlayKey,
            network: String,
        ): Result<Unit> {
            events += "underlay:${key.networkHandle}:$network"
            return Result.success(Unit)
        }

        override fun publishMihomoDns(
            key: AndroidUnderlayKey,
            dnsServers: List<String>,
        ): Result<Unit> {
            beforeDns?.also { beforeDns = null }?.invoke()
            events += "dns:${key.networkHandle}:${dnsServers.joinToString(",")}"
            return dnsFailure?.let(Result.Companion::failure) ?: Result.success(Unit)
        }

        override fun clearAppliedRoute(physicalEpoch: AndroidVpnPhysicalEpoch): Result<Unit> {
            events += "clear"
            val failure = if (clearFailuresRemaining > 0) {
                clearFailuresRemaining -= 1
                IllegalStateException("clear failed once")
            } else {
                clearFailure
            }
            return failure?.let(Result.Companion::failure) ?: Result.success(Unit)
        }
    }

    private companion object {
        val REF = AndroidTunnelSessionRef("a".repeat(64), 1L)
        val FOREIGN_REF = AndroidTunnelSessionRef("b".repeat(64), 2L)
    }
}

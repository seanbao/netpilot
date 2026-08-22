package app.netpilot.android

import java.util.Collections
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnTunDeviceTest {
    @Test
    fun mihomoSystemStackResourceSnapshotKeepsOwningUidInsideVpn() {
        val application = AndroidTunPlanApplier.apply(
            plan = AndroidMihomoTunSpec.plan(
                sdkInt = 35,
                ownPackageName = "app.netpilot.android",
            ),
            target = NoOpTunPlanTarget,
        )
        val resource = AndroidVpnTunResource<Any> {}

        resource.attach(Any(), REF_A, selfExcluded = application.selfExcluded)

        assertEquals(
            AndroidVpnTunResourceSnapshot(
                open = true,
                owner = REF_A,
                selfExcluded = false,
                tunGeneration = 1L,
                lastTunGeneration = 1L,
            ),
            resource.snapshot(),
        )
    }

    @Test
    fun cleanupCannotDetachNewerExactOwner() {
        val closed = mutableListOf<Any>()
        val resource = AndroidVpnTunResource<Any>(closed::add)
        val descriptor = Any()

        resource.attach(descriptor, REF_B, selfExcluded = true)
        val result = resource.closeOwnedBy(setOf(REF_A))

        assertTrue(result.isFailure)
        assertEquals(
            "Android TUN close owner does not match",
            result.exceptionOrNull()?.message,
        )
        assertTrue(closed.isEmpty())
        assertEquals(
            AndroidVpnTunResourceSnapshot(
                open = true,
                owner = REF_B,
                selfExcluded = true,
                tunGeneration = 1L,
                lastTunGeneration = 1L,
            ),
            resource.snapshot(),
        )
    }

    @Test
    fun exactOwnerCloseAtomicallyDetachesDescriptorAndSelfExclusion() {
        val closed = mutableListOf<Any>()
        val resource = AndroidVpnTunResource<Any>(closed::add)
        val descriptor = Any()

        resource.attach(descriptor, owner = null, selfExcluded = true)
        resource.claimOwner(REF_A)
        val result = resource.closeOwnedBy(setOf(REF_A))

        assertTrue(result.isSuccess)
        assertEquals(1, closed.size)
        assertSame(descriptor, closed.single())
        assertEquals(
            AndroidVpnTunResourceSnapshot(
                open = false,
                owner = null,
                selfExcluded = false,
                tunGeneration = null,
                lastTunGeneration = 1L,
                lastClosedTunGeneration = 1L,
            ),
            resource.snapshot(),
        )
    }

    @Test
    fun firstCloseFailureRetainsExactReceiptAndSecondAttemptSucceeds() {
        val failure = IllegalStateException("close failed")
        var closeAttempts = 0
        val descriptor = Any()
        val resource = AndroidVpnTunResource<Any> {
            closeAttempts += 1
            if (closeAttempts == 1) throw failure
            assertSame(descriptor, it)
        }
        resource.attach(descriptor, REF_A, selfExcluded = true)

        val first = resource.closeOwnedBy(setOf(REF_A))

        assertTrue(first.isFailure)
        assertSame(failure, first.exceptionOrNull())
        assertEquals(
            AndroidVpnTunResourceSnapshot(
                open = true,
                owner = REF_A,
                selfExcluded = true,
                tunGeneration = 1L,
                lastTunGeneration = 1L,
                closingOwner = REF_A,
                closingTunGeneration = 1L,
            ),
            resource.snapshot(),
        )

        val wrongOwner = resource.closeOwnedBy(setOf(REF_B))
        assertTrue(wrongOwner.isFailure)
        assertEquals(
            "Android TUN close owner does not match",
            wrongOwner.exceptionOrNull()?.message,
        )
        assertEquals(1, closeAttempts)

        val second = resource.closeOwnedBy(setOf(REF_A))

        assertTrue(second.isSuccess)
        assertEquals(2, closeAttempts)
        assertEquals(
            AndroidVpnTunResourceSnapshot(
                open = false,
                owner = null,
                selfExcluded = false,
                tunGeneration = null,
                lastTunGeneration = 1L,
                lastClosedTunGeneration = 1L,
            ),
            resource.snapshot(),
        )
    }

    @Test
    fun replacementAttachClosesCandidateAndPreservesCurrentDescriptor() {
        val closed = mutableListOf<Any>()
        val resource = AndroidVpnTunResource<Any>(closed::add)
        val current = Any()
        val candidate = Any()
        resource.attach(current, REF_A, selfExcluded = false)

        assertThrows(IllegalStateException::class.java) {
            resource.attach(candidate, REF_B, selfExcluded = true)
        }

        assertEquals(listOf(candidate), closed)
        assertEquals(
            AndroidVpnTunResourceSnapshot(
                open = true,
                owner = REF_A,
                selfExcluded = false,
                tunGeneration = 1L,
                lastTunGeneration = 2L,
            ),
            resource.snapshot(),
        )
        assertTrue(resource.closeOwnedBy(setOf(REF_A)).isSuccess)
        assertEquals(listOf(candidate, current), closed)
    }

    @Test
    fun successfulRebuildIncrementsGenerationWhileOwnerClaimDoesNot() {
        val resource = AndroidVpnTunResource<Any> {}
        val first = Any()
        resource.attach(first, REF_A, selfExcluded = false)
        val firstGeneration = resource.snapshot().tunGeneration

        resource.claimOwner(REF_B)

        assertEquals(firstGeneration, resource.snapshot().tunGeneration)
        assertEquals(firstGeneration, resource.snapshot().lastTunGeneration)
        assertTrue(resource.closeOwnedBy(setOf(REF_B)).isSuccess)
        assertFalse(resource.snapshot().open)
        assertEquals(null, resource.snapshot().tunGeneration)
        assertEquals(firstGeneration, resource.snapshot().lastTunGeneration)

        resource.attach(Any(), REF_A, selfExcluded = true)

        assertEquals(2L, resource.snapshot().tunGeneration)
        assertEquals(2L, resource.snapshot().lastTunGeneration)
    }

    @Test
    fun reservationExposesExactGenerationBeforeAttachAndIsSingleUse() {
        val closed = mutableListOf<Any>()
        val resource = AndroidVpnTunResource<Any>(closed::add)
        val reservation = resource.reserveTunGeneration()

        assertEquals(1L, reservation.tunGeneration)
        assertEquals(
            AndroidVpnTunResourceSnapshot(
                open = false,
                owner = null,
                selfExcluded = false,
                tunGeneration = null,
                lastTunGeneration = 1L,
                pendingTunGeneration = 1L,
            ),
            resource.snapshot(),
        )

        val active = Any()
        resource.attach(reservation, active, REF_A, selfExcluded = false)

        assertEquals(1L, resource.snapshot().tunGeneration)
        assertEquals(null, resource.snapshot().pendingTunGeneration)
        val repeatedCandidate = Any()
        val failure = assertThrows(IllegalStateException::class.java) {
            resource.attach(reservation, repeatedCandidate, REF_B, selfExcluded = true)
        }
        assertEquals("Android TUN generation reservation is stale", failure.message)
        assertEquals(listOf(repeatedCandidate), closed)
        assertEquals(1L, resource.snapshot().tunGeneration)
        assertEquals(1L, resource.snapshot().lastTunGeneration)
    }

    @Test
    fun cancelledReservationLeavesGapAndNextReservationAdvances() {
        val resource = AndroidVpnTunResource<Any> {}
        val first = resource.reserveTunGeneration()

        assertTrue(resource.cancelTunGenerationReservation(first))
        assertFalse(resource.cancelTunGenerationReservation(first))
        assertEquals(null, resource.snapshot().pendingTunGeneration)
        assertEquals(1L, resource.snapshot().lastTunGeneration)
        assertFalse(resource.snapshot().confirmsClosed(first.tunGeneration))

        val second = resource.reserveTunGeneration()

        assertEquals(2L, second.tunGeneration)
        assertFalse(resource.cancelTunGenerationReservation(first))
        assertEquals(2L, resource.snapshot().pendingTunGeneration)
        assertEquals(2L, resource.snapshot().lastTunGeneration)
    }

    @Test
    fun duplicateAndForeignReservationsFailClosedWithoutInvalidatingExactPendingTicket() {
        val closed = mutableListOf<Any>()
        val resource = AndroidVpnTunResource<Any>(closed::add)
        val exact = resource.reserveTunGeneration()
        val duplicateFailure = assertThrows(IllegalStateException::class.java) {
            resource.reserveTunGeneration()
        }
        assertEquals(
            "an Android TUN generation reservation is already pending",
            duplicateFailure.message,
        )

        val foreign = AndroidVpnTunResource<Any> {}
            .reserveTunGeneration()
        val foreignCandidate = Any()
        val foreignFailure = assertThrows(IllegalStateException::class.java) {
            resource.attach(foreign, foreignCandidate, REF_B, selfExcluded = true)
        }

        assertEquals("Android TUN generation reservation is stale", foreignFailure.message)
        assertEquals(listOf(foreignCandidate), closed)
        assertEquals(exact.tunGeneration, resource.snapshot().pendingTunGeneration)
        assertEquals(exact.tunGeneration, resource.snapshot().lastTunGeneration)

        resource.attach(exact, Any(), REF_A, selfExcluded = false)

        assertEquals(exact.tunGeneration, resource.snapshot().tunGeneration)
        assertEquals(null, resource.snapshot().pendingTunGeneration)
    }

    @Test
    fun closingActiveDescriptorPreservesPendingReservationForItsExactAttach() {
        val resource = AndroidVpnTunResource<Any> {}
        resource.attach(Any(), REF_A, selfExcluded = false)
        val pending = resource.reserveTunGeneration()

        assertTrue(resource.closeOwnedBy(setOf(REF_A)).isSuccess)

        assertEquals(
            AndroidVpnTunResourceSnapshot(
                open = false,
                owner = null,
                selfExcluded = false,
                tunGeneration = null,
                lastTunGeneration = 2L,
                pendingTunGeneration = 2L,
                lastClosedTunGeneration = 1L,
            ),
            resource.snapshot(),
        )

        assertFalse(resource.snapshot().confirmsClosed(1L))
        assertFalse(resource.snapshot().confirmsClosed(pending.tunGeneration))
        resource.attach(pending, Any(), REF_B, selfExcluded = true)

        assertEquals(2L, resource.snapshot().tunGeneration)
        assertEquals(2L, resource.snapshot().lastTunGeneration)
        assertEquals(null, resource.snapshot().pendingTunGeneration)
    }

    @Test
    fun exactReservationRejectedByActiveDescriptorIsConsumedAndCannotBeRetried() {
        val closed = mutableListOf<Any>()
        val resource = AndroidVpnTunResource<Any>(closed::add)
        val active = Any()
        resource.attach(active, REF_A, selfExcluded = false)
        val pending = resource.reserveTunGeneration()
        val firstCandidate = Any()

        assertThrows(IllegalStateException::class.java) {
            resource.attach(pending, firstCandidate, REF_B, selfExcluded = true)
        }

        assertEquals(listOf(firstCandidate), closed)
        assertEquals(1L, resource.snapshot().tunGeneration)
        assertEquals(2L, resource.snapshot().lastTunGeneration)
        assertEquals(null, resource.snapshot().pendingTunGeneration)

        assertTrue(resource.closeOwnedBy(setOf(REF_A)).isSuccess)
        val repeatedCandidate = Any()
        val repeated = assertThrows(IllegalStateException::class.java) {
            resource.attach(pending, repeatedCandidate, REF_B, selfExcluded = true)
        }

        assertEquals("Android TUN generation reservation is stale", repeated.message)
        assertEquals(listOf(firstCandidate, active, repeatedCandidate), closed)
        assertFalse(resource.snapshot().open)
    }

    @Test
    fun persistentCloseFailureRetainsDescriptorOwnerAndGenerationAcrossRetries() {
        var closeAttempts = 0
        val descriptor = Any()
        val resource = AndroidVpnTunResource<Any> {
            assertSame(descriptor, it)
            closeAttempts += 1
            throw IllegalStateException("close failed $closeAttempts")
        }
        resource.attach(descriptor, REF_A, selfExcluded = true)

        val first = resource.closeOwnedBy(setOf(REF_A))
        val second = resource.closeOwnedBy(setOf(REF_A))

        assertEquals("close failed 1", first.exceptionOrNull()?.message)
        assertEquals("close failed 2", second.exceptionOrNull()?.message)
        assertEquals(2, closeAttempts)
        val reserveFailure = assertThrows(IllegalStateException::class.java) {
            resource.reserveTunGeneration()
        }
        assertEquals(
            "cannot reserve an Android TUN generation while descriptor close is pending",
            reserveFailure.message,
        )
        assertEquals(
            AndroidVpnTunResourceSnapshot(
                open = true,
                owner = REF_A,
                selfExcluded = true,
                tunGeneration = 1L,
                lastTunGeneration = 1L,
                closingOwner = REF_A,
                closingTunGeneration = 1L,
            ),
            resource.snapshot(),
        )
    }

    @Test
    fun wrongOrAbsentOwnerNeverReportsCloseSuccess() {
        val closed = mutableListOf<Any>()
        val resource = AndroidVpnTunResource<Any>(closed::add)
        val descriptor = Any()
        resource.attach(descriptor, owner = null, selfExcluded = false)

        val absentOwner = resource.closeOwnedBy(setOf(REF_A))

        assertTrue(absentOwner.isFailure)
        assertEquals(
            "cannot close Android TUN without an exact owner",
            absentOwner.exceptionOrNull()?.message,
        )
        assertTrue(closed.isEmpty())
        resource.claimOwner(REF_A)

        val wrongOwner = resource.closeOwnedBy(setOf(REF_B))

        assertTrue(wrongOwner.isFailure)
        assertEquals(
            "Android TUN close owner does not match",
            wrongOwner.exceptionOrNull()?.message,
        )
        assertTrue(closed.isEmpty())
        assertEquals(REF_A, resource.snapshot().owner)
        assertEquals(1L, resource.snapshot().tunGeneration)
    }

    @Test
    fun successfulCloseCannotBeRepeatedAsFalseSuccess() {
        val closed = mutableListOf<Any>()
        val descriptor = Any()
        val resource = AndroidVpnTunResource<Any>(closed::add)
        resource.attach(descriptor, REF_A, selfExcluded = false)

        assertTrue(resource.closeOwnedBy(setOf(REF_A)).isSuccess)
        val repeated = resource.closeOwnedBy(setOf(REF_A))

        assertTrue(repeated.isFailure)
        assertEquals(
            "cannot close Android TUN without an active descriptor",
            repeated.exceptionOrNull()?.message,
        )
        assertEquals(listOf(descriptor), closed)
    }

    @Test
    fun concurrentCloseBlocksOwnerGenerationAndReplacementMutationFailClosed() {
        val active = Any()
        val rejectedCandidate = Any()
        val closeEntered = CountDownLatch(1)
        val releaseClose = CountDownLatch(1)
        val rejectedDescriptors = Collections.synchronizedList(mutableListOf<Any>())
        val resource = AndroidVpnTunResource<Any> { descriptor ->
            if (descriptor === active) {
                closeEntered.countDown()
                check(releaseClose.await(5, TimeUnit.SECONDS)) {
                    "timed out waiting to release descriptor close"
                }
            } else {
                rejectedDescriptors.add(descriptor)
            }
        }
        resource.attach(active, REF_A, selfExcluded = true)
        val executor = Executors.newSingleThreadExecutor()
        val firstClose = executor.submit<Result<Unit>> {
            resource.closeOwnedBy(setOf(REF_A))
        }

        try {
            assertTrue(closeEntered.await(5, TimeUnit.SECONDS))
            assertEquals(
                AndroidVpnTunResourceSnapshot(
                    open = true,
                    owner = REF_A,
                    selfExcluded = true,
                    tunGeneration = 1L,
                    lastTunGeneration = 1L,
                    closingOwner = REF_A,
                    closingTunGeneration = 1L,
                    closeAttemptInProgress = true,
                ),
                resource.snapshot(),
            )

            val concurrentClose = resource.closeOwnedBy(setOf(REF_A))
            assertTrue(concurrentClose.isFailure)
            assertEquals(
                "Android TUN close attempt is already in progress",
                concurrentClose.exceptionOrNull()?.message,
            )
            val claimFailure = assertThrows(IllegalStateException::class.java) {
                resource.claimOwner(REF_B)
            }
            assertEquals(
                "cannot claim Android TUN ownership while descriptor close is pending",
                claimFailure.message,
            )
            val reserveFailure = assertThrows(IllegalStateException::class.java) {
                resource.reserveTunGeneration()
            }
            assertEquals(
                "cannot reserve an Android TUN generation while descriptor close is pending",
                reserveFailure.message,
            )
            val attachFailure = assertThrows(IllegalStateException::class.java) {
                resource.attach(rejectedCandidate, REF_B, selfExcluded = false)
            }
            assertEquals(
                "cannot reserve an Android TUN generation while descriptor close is pending",
                attachFailure.message,
            )
            assertEquals(listOf(rejectedCandidate), rejectedDescriptors)
            assertEquals(1L, resource.snapshot().lastTunGeneration)
            releaseClose.countDown()
            assertTrue(firstClose.get(5, TimeUnit.SECONDS).isSuccess)
        } finally {
            releaseClose.countDown()
            executor.shutdownNow()
        }

        assertFalse(resource.snapshot().open)
    }

    @Test
    fun exactPendingAttachDuringCloseIsConsumedWithoutChangingActiveGeneration() {
        val active = Any()
        val rejectedCandidate = Any()
        val closeEntered = CountDownLatch(1)
        val releaseClose = CountDownLatch(1)
        val rejectedDescriptors = Collections.synchronizedList(mutableListOf<Any>())
        val resource = AndroidVpnTunResource<Any> { descriptor ->
            if (descriptor === active) {
                closeEntered.countDown()
                check(releaseClose.await(5, TimeUnit.SECONDS)) {
                    "timed out waiting to release descriptor close"
                }
            } else {
                rejectedDescriptors.add(descriptor)
            }
        }
        resource.attach(active, REF_A, selfExcluded = false)
        val pending = resource.reserveTunGeneration()
        val executor = Executors.newSingleThreadExecutor()
        val close = executor.submit<Result<Unit>> {
            resource.closeOwnedBy(setOf(REF_A))
        }

        try {
            assertTrue(closeEntered.await(5, TimeUnit.SECONDS))
            val attachFailure = assertThrows(IllegalStateException::class.java) {
                resource.attach(pending, rejectedCandidate, REF_B, selfExcluded = true)
            }

            assertEquals(
                "cannot attach an Android TUN while descriptor close is pending",
                attachFailure.message,
            )
            assertEquals(listOf(rejectedCandidate), rejectedDescriptors)
            assertEquals(null, resource.snapshot().pendingTunGeneration)
            assertEquals(1L, resource.snapshot().tunGeneration)
            assertEquals(2L, resource.snapshot().lastTunGeneration)
            assertEquals(1L, resource.snapshot().closingTunGeneration)
            releaseClose.countDown()
            assertTrue(close.get(5, TimeUnit.SECONDS).isSuccess)
        } finally {
            releaseClose.countDown()
            executor.shutdownNow()
        }

        val next = resource.reserveTunGeneration()
        assertEquals(3L, next.tunGeneration)
    }

    @Test
    fun exhaustedGenerationClosesCandidateAndFailsClosed() {
        val closed = mutableListOf<Any>()
        val candidate = Any()
        val resource = AndroidVpnTunResource(
            closeDescriptor = closed::add,
            initialLastTunGeneration = Long.MAX_VALUE,
        )

        val failure = assertThrows(IllegalStateException::class.java) {
            resource.attach(candidate, REF_A, selfExcluded = false)
        }

        assertEquals("Android TUN generation exhausted", failure.message)
        assertEquals(listOf(candidate), closed)
        assertEquals(
            AndroidVpnTunResourceSnapshot(
                open = false,
                owner = null,
                selfExcluded = false,
                tunGeneration = null,
                lastTunGeneration = Long.MAX_VALUE,
            ),
            resource.snapshot(),
        )
    }

    private companion object {
        val REF_A = AndroidTunnelSessionRef("a".repeat(64), 1)
        val REF_B = AndroidTunnelSessionRef("b".repeat(64), 2)
    }
}

private object NoOpTunPlanTarget : AndroidTunPlanTarget {
    override fun addAddress(address: String, prefix: Int) = Unit
    override fun addDnsServer(address: String) = Unit
    override fun addRoute(address: String, prefix: Int) = Unit
    override fun addAllowedApplication(packageName: String) = Unit
    override fun addDisallowedApplication(packageName: String) = Unit
}

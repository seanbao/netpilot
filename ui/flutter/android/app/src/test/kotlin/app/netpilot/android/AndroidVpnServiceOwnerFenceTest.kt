package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnServiceOwnerFenceTest {
    @Test
    fun delayedOldDestroyCannotCleanOrReleaseNewServiceInstance() {
        val fence = AndroidVpnServiceOwnerFence<Any>()
        val old = Any()
        val replacement = Any()
        val cleaned = mutableListOf<Any>()

        val oldLease = fence.replace(old).lease
        val replacementCommit = fence.replace(replacement)
        replacementCommit.cleanupRetired(cleaned::add)
        val replacementLease = replacementCommit.lease
        assertFalse(fence.releaseIfOwner(old, cleaned::add))

        assertEquals(1L, oldLease.generation)
        assertEquals(2L, replacementLease.generation)
        assertSame(replacement, fence.current)
        assertEquals(listOf(old), cleaned)
        assertFalse(fence.mayFinalize(old, oldLease.generation))
        assertTrue(fence.mayFinalize(replacement, replacementLease.generation))
    }

    @Test
    fun exactOwnerDestroyCleansBeforePublishingNoOwner() {
        val fence = AndroidVpnServiceOwnerFence<Any>()
        val owner = Any()
        var observedDuringCleanup: Any? = null
        val lease = fence.replace(owner).lease

        assertTrue(
            fence.releaseIfOwner(owner) {
                observedDuringCleanup = fence.current
            },
        )

        assertSame(owner, observedDuringCleanup)
        assertEquals(null, fence.current)
        assertTrue(fence.mayFinalize(owner, lease.generation))
    }

    @Test
    fun replacementIsCommittedBeforeRetiredOwnerCleanupCanFinalize() {
        val fence = AndroidVpnServiceOwnerFence<Any>()
        val retired = Any()
        val replacement = Any()
        val retiredLease = fence.replace(retired).lease

        var retiredCouldFinalizeDuringCleanup = true
        var replacementCouldFinalizeDuringCleanup = false
        val commit = fence.replace(replacement) {
            assertSame(retired, fence.current)
            retiredCouldFinalizeDuringCleanup = fence.mayFinalize(retired, retiredLease.generation)
        }
        check(commit.retiredOwner === retired)
        commit.cleanupRetired {
            replacementCouldFinalizeDuringCleanup =
                fence.mayFinalize(replacement, commit.lease.generation)
        }

        assertSame(replacement, fence.current)
        assertFalse(retiredCouldFinalizeDuringCleanup)
        assertTrue(replacementCouldFinalizeDuringCleanup)
    }

    @Test
    fun replacementDuringOwnerCallMakesItsPostCallOutcomeUncertain() {
        val fence = AndroidVpnServiceOwnerFence<Any>()
        val first = Any()
        val replacement = Any()
        val lease = fence.replace(first).lease

        assertTrue(fence.mayFinalize(first, lease.generation))
        fence.replace(replacement)
        val outcomeUncertain = !fence.mayFinalize(first, lease.generation)

        assertTrue(outcomeUncertain)
        assertSame(replacement, fence.current)
    }

    @Test
    fun failedPreviousRevocationLeavesAnExplicitFailClosedGenerationGap() {
        val fence = AndroidVpnServiceOwnerFence<Any>()
        val first = Any()
        val replacement = Any()
        val firstLease = fence.replace(first).lease

        assertThrows(IllegalStateException::class.java) {
            fence.replace(
                owner = replacement,
                revokePrevious = {
                    throw IllegalStateException("injected revocation failure")
                },
            )
        }

        assertSame(first, fence.current)
        assertFalse(fence.mayFinalize(first, firstLease.generation))
        assertThrows(IllegalStateException::class.java) {
            fence.captureCurrent { owner, _ -> owner }
        }
    }
}

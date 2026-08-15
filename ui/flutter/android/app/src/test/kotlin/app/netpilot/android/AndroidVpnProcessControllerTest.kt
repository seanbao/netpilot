package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnProcessControllerTest {
    @Test
    fun replacementAndReleasePreserveExactServiceLeaseFinalization() {
        val process = AndroidVpnProcessState<Any>()
        val first = Any()
        val replacement = Any()
        val cleaned = mutableListOf<Any>()
        var runtimeProofRearms = 0

        val firstLease = process.replaceOwner(first) { runtimeProofRearms += 1 }.lease
        val replacementCommit = process.replaceOwner(replacement) { runtimeProofRearms += 1 }
        replacementCommit.cleanupRetired(cleaned::add)
        val replacementLease = replacementCommit.lease
        val duplicateCommit = process.replaceOwner(replacement) { runtimeProofRearms += 1 }

        assertEquals(listOf(first), cleaned)
        assertEquals(2, runtimeProofRearms)
        assertEquals(replacementLease, duplicateCommit.lease)
        assertNull(duplicateCommit.retiredOwner)
        assertSame(replacement, process.activeOwner)
        assertFalse(process.mayFinalize(first, firstLease.generation))
        assertTrue(process.releaseOwner(replacement, cleaned::add))
        assertNull(process.activeOwner)
        assertTrue(process.mayFinalize(replacement, replacementLease.generation))
        assertEquals(listOf(first, replacement), cleaned)
    }

    @Test
    fun statusTrackerBelongsToTheSameProcessStateAcrossOwnerReplacement() {
        val tracker = AndroidVpnStatusTracker(clock = { 10L })
        val process = AndroidVpnProcessState<Any>(statusTracker = tracker)
        val first = Any()
        val replacement = Any()

        process.replaceOwner(first)
        process.statusTracker.markStopping()
        val cleanupRevision = process.statusTracker.currentMutationRevision()
        process.replaceOwner(replacement)

        assertSame(tracker, process.statusTracker)
        assertEquals("stopping", process.statusTracker.currentStatus)
        assertEquals(cleanupRevision, process.statusTracker.currentMutationRevision())
    }

    @Test
    fun failedRuntimeProofRearmCannotPublishAnOwnerWithoutALease() {
        val process = AndroidVpnProcessState<Any>()
        val first = Any()
        val replacement = Any()
        process.replaceOwner(first)

        assertThrows(IllegalStateException::class.java) {
            process.replaceOwner(replacement) {
                throw IllegalStateException("disk full")
            }
        }

        assertSame(first, process.activeOwner)
    }

    @Test
    fun committedReplacementSurvivesRetiredOwnerCleanupFailure() {
        val process = AndroidVpnProcessState<Any>()
        val first = Any()
        val replacement = Any()
        val firstLease = process.replaceOwner(first).lease

        val commit = process.replaceOwner(replacement)
        assertThrows(IllegalStateException::class.java) {
            commit.cleanupRetired {
                throw IllegalStateException("retired cleanup failed")
            }
        }

        assertSame(replacement, process.activeOwner)
        assertFalse(process.mayFinalize(first, firstLease.generation))
        assertTrue(process.mayFinalize(replacement, commit.lease.generation))
    }

    @Test
    fun diagnosticCaptureExcludesOwnerReplacementUntilBundleReturns() {
        val process = AndroidVpnProcessState<Any>()
        val first = Any()
        val replacement = Any()
        process.replaceOwner(first)
        val captureStarted = CountDownLatch(1)
        val releaseCapture = CountDownLatch(1)
        val replacementFinished = CountDownLatch(1)
        val executor = Executors.newFixedThreadPool(2)

        try {
            val capture = executor.submit<Any?> {
                process.captureActiveOwner { owner, lease ->
                    assertSame(first, owner)
                    assertEquals(1L, lease.generation)
                    captureStarted.countDown()
                    assertTrue(releaseCapture.await(2, TimeUnit.SECONDS))
                    owner
                }
            }
            assertTrue(captureStarted.await(2, TimeUnit.SECONDS))
            val replacementTask = executor.submit {
                process.replaceOwner(replacement)
                replacementFinished.countDown()
            }

            assertFalse(replacementFinished.await(100, TimeUnit.MILLISECONDS))
            releaseCapture.countDown()
            assertSame(first, capture.get(2, TimeUnit.SECONDS))
            replacementTask.get(2, TimeUnit.SECONDS)
            assertSame(replacement, process.activeOwner)
        } finally {
            releaseCapture.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun diagnosticCaptureExcludesOwnerReleaseUntilBundleReturns() {
        val process = AndroidVpnProcessState<Any>()
        val owner = Any()
        process.replaceOwner(owner)
        val captureStarted = CountDownLatch(1)
        val releaseCapture = CountDownLatch(1)
        val releaseFinished = CountDownLatch(1)
        val executor = Executors.newFixedThreadPool(2)

        try {
            val capture = executor.submit<Any?> {
                process.captureActiveOwner { captured, _ ->
                    captureStarted.countDown()
                    assertTrue(releaseCapture.await(2, TimeUnit.SECONDS))
                    captured
                }
            }
            assertTrue(captureStarted.await(2, TimeUnit.SECONDS))
            val releaseTask = executor.submit {
                process.releaseOwner(owner) {}
                releaseFinished.countDown()
            }

            assertFalse(releaseFinished.await(100, TimeUnit.MILLISECONDS))
            releaseCapture.countDown()
            assertSame(owner, capture.get(2, TimeUnit.SECONDS))
            releaseTask.get(2, TimeUnit.SECONDS)
            assertNull(process.activeOwner)
        } finally {
            releaseCapture.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun generationAdvanceBetweenOwnerAndGenerationReadsFailsClosed() {
        val fence = AndroidVpnServiceOwnerFence<Any>()
        val first = Any()
        val replacement = Any()
        val firstLease = fence.replace(first).lease
        val entryRead = CountDownLatch(1)
        val finishRead = CountDownLatch(1)
        val executor = Executors.newSingleThreadExecutor()

        try {
            val result = executor.submit<Boolean> {
                fence.mayFinalize(first, firstLease.generation) {
                    entryRead.countDown()
                    assertTrue(finishRead.await(2, TimeUnit.SECONDS))
                }
            }
            assertTrue(entryRead.await(2, TimeUnit.SECONDS))
            fence.replace(replacement)
            finishRead.countDown()

            assertFalse(result.get(2, TimeUnit.SECONDS))
            assertSame(replacement, fence.current)
        } finally {
            finishRead.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun failedPreviousOwnerRevocationPoisonsProcessAndPreservesFailure() {
        val restartReasons = mutableListOf<String>()
        val reported = mutableListOf<String>()
        val failure = IllegalStateException("injected revocation failure")

        val thrown = assertThrows(IllegalStateException::class.java) {
            fenceVpnServiceOwnerReplacementWithRestartGuard(
                revokePrevious = { throw failure },
                markRestartRequired = restartReasons::add,
                reportFailure = { reason, observed ->
                    assertSame(failure, observed)
                    reported += reason
                },
            )
        }

        assertSame(failure, thrown)
        assertEquals(1, restartReasons.size)
        assertEquals(restartReasons, reported)
    }

    @Test
    fun failedOwnerPreparationLeavesPreviousOwnerCurrentAndFinalizable() {
        val process = AndroidVpnProcessState<Any>()
        val first = Any()
        val replacement = Any()
        val firstLease = process.replaceOwner(first).lease

        assertThrows(IllegalStateException::class.java) {
            process.replaceOwner(
                owner = replacement,
                prepareOwner = { _, _ ->
                    throw IllegalStateException("owner lease install failed")
                },
            )
        }

        assertSame(first, process.activeOwner)
        assertSame(first, process.captureActiveOwner { owner, _ -> owner })
        assertTrue(process.mayFinalize(first, firstLease.generation))
    }
}

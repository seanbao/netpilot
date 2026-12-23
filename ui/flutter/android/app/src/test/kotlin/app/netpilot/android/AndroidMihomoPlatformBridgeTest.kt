package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidMihomoPlatformBridgeTest {
    @Test
    fun `background handshakes require the same non bootstrap VPN owner throughout the call`() {
        val token = Any()
        val bridge = AndroidMihomoPlatformBridge
        try {
            assertFalse(bridge.backgroundHandshakeAllowed(3, 4))
            bridge.attach(token) { true }
            assertFalse(bridge.backgroundHandshakeAllowed(3, 4))
            bridge.attach(token, { true }, null) { generation, revision -> generation == 3L && revision == 4L }
            assertTrue(bridge.backgroundHandshakeAllowed(3, 4))
            assertFalse(bridge.backgroundHandshakeAllowed(3, 5))
            bridge.attach(token, { true }, null) { _, _ -> error("power unavailable") }
            assertFalse(bridge.backgroundHandshakeAllowed(3, 4))
            bridge.attach(token, { true }, null) { _, _ ->
                bridge.detach(token)
                true
            }
            assertFalse(bridge.backgroundHandshakeAllowed(3, 4))
        } finally {
            bridge.detach(token)
        }
    }

    @Test
    fun `telemetry distinguishes protected rejected exceptional and ownerless sockets`() {
        assertFalse(AndroidMihomoPlatformBridge.hasOwnerForTests())
        val before = AndroidMihomoPlatformBridge.telemetrySnapshot()
        val token = Any()
        AndroidMihomoPlatformBridge.attach(token) { fd ->
            when (fd) {
                10 -> true
                11 -> false
                else -> error("protect failed")
            }
        }
        try {
            assertTrue(AndroidMihomoPlatformBridge.protectSocket(10))
            assertFalse(AndroidMihomoPlatformBridge.protectSocket(11))
            val failure = runCatching {
                AndroidMihomoPlatformBridge.protectSocket(12)
            }.exceptionOrNull()
            assertEquals("protect failed", failure?.message)

            with(AndroidMihomoPlatformBridge.telemetrySnapshot()) {
                assertTrue(attached)
                assertTrue(generation > 0)
                assertEquals(3L, attemptCount - before.attemptCount)
                assertEquals(1L, successCount - before.successCount)
                assertEquals(2L, failureCount - before.failureCount)
                assertEquals(before.withoutOwnerCount, withoutOwnerCount)
            }
        } finally {
            AndroidMihomoPlatformBridge.detach(token)
        }

        assertFalse(AndroidMihomoPlatformBridge.protectSocket(13))
        with(AndroidMihomoPlatformBridge.telemetrySnapshot()) {
            assertFalse(attached)
            assertEquals(3L, attemptCount - before.attemptCount)
            assertEquals(1L, successCount - before.successCount)
            assertEquals(2L, failureCount - before.failureCount)
            assertEquals(before.withoutOwnerCount + 1L, withoutOwnerCount)
        }
    }

    @Test
    fun `detach preserves terminal counters from an in-flight protect callback`() {
        assertDetachedInFlightOutcome(expectedResult = true, expectedFailure = null) { true }
    }

    @Test
    fun `detach preserves a rejected in-flight protect callback`() {
        assertDetachedInFlightOutcome(expectedResult = false, expectedFailure = null) { false }
    }

    @Test
    fun `detach preserves an exceptional in-flight protect callback`() {
        assertDetachedInFlightOutcome(
            expectedResult = null,
            expectedFailure = "protect exploded",
        ) { error("protect exploded") }
    }

    @Test
    fun `old successful in-flight completion remains observable after a new owner attaches`() {
        assertReattachedInFlightOutcome(
            expectedResult = true,
            expectedFailure = null,
        ) { true }
    }

    @Test
    fun `old rejected in-flight completion remains observable after a new owner attaches`() {
        assertReattachedInFlightOutcome(
            expectedResult = false,
            expectedFailure = null,
        ) { false }
    }

    @Test
    fun `old exceptional in-flight completion remains observable after a new owner attaches`() {
        assertReattachedInFlightOutcome(
            expectedResult = null,
            expectedFailure = "old protect exploded",
        ) { error("old protect exploded") }
    }

    private fun assertDetachedInFlightOutcome(
        expectedResult: Boolean?,
        expectedFailure: String?,
        outcome: () -> Boolean,
    ) {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val result = AtomicReference<Boolean?>()
        val failure = AtomicReference<Throwable?>()
        val token = Any()
        val before = AndroidMihomoPlatformBridge.telemetrySnapshot()
        val detachStarted = CountDownLatch(1)
        val detachFinished = CountDownLatch(1)
        AndroidMihomoPlatformBridge.attach(token) {
            entered.countDown()
            check(release.await(5, TimeUnit.SECONDS)) { "protect callback was not released" }
            outcome()
        }
        val callback = Thread {
            runCatching { AndroidMihomoPlatformBridge.protectSocket(20) }
                .onSuccess(result::set)
                .onFailure(failure::set)
        }.apply { start() }

        assertTrue("protect callback did not start", entered.await(5, TimeUnit.SECONDS))
        val detach = Thread {
            detachStarted.countDown()
            AndroidMihomoPlatformBridge.detach(token)
            detachFinished.countDown()
        }.apply { start() }
        assertTrue("detach did not start", detachStarted.await(5, TimeUnit.SECONDS))
        assertFalse(
            "detach returned while the old owner callback was still active",
            detachFinished.await(100, TimeUnit.MILLISECONDS),
        )
        release.countDown()
        callback.join(5_000)
        detach.join(5_000)
        assertFalse("protect callback did not settle", callback.isAlive)
        assertFalse("detach did not settle", detach.isAlive)
        assertEquals(expectedResult, result.get())
        assertEquals(expectedFailure, failure.get()?.message)

        with(AndroidMihomoPlatformBridge.telemetrySnapshot()) {
            assertFalse(attached)
            assertEquals(1L, attemptCount - before.attemptCount)
            assertEquals(
                if (expectedResult == true) 1L else 0L,
                successCount - before.successCount,
            )
            assertEquals(
                if (expectedResult == true) 0L else 1L,
                failureCount - before.failureCount,
            )
            assertEquals(
                attemptCount - before.attemptCount,
                (successCount - before.successCount) + (failureCount - before.failureCount),
            )
            assertEquals(attemptCount, successCount + failureCount)
            assertEquals(before.withoutOwnerCount, withoutOwnerCount)
        }
    }

    private fun assertReattachedInFlightOutcome(
        expectedResult: Boolean?,
        expectedFailure: String?,
        oldOutcome: () -> Boolean,
    ) {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val oldResult = AtomicReference<Boolean?>()
        val oldFailure = AtomicReference<Throwable?>()
        val newDelegateCalls = AtomicInteger()
        val oldToken = Any()
        val newToken = Any()
        val before = AndroidMihomoPlatformBridge.telemetrySnapshot()
        val transitionStarted = CountDownLatch(1)
        val successorAttached = CountDownLatch(1)
        AndroidMihomoPlatformBridge.attach(oldToken) {
            entered.countDown()
            check(release.await(5, TimeUnit.SECONDS)) {
                "old protect callback was not released"
            }
            oldOutcome()
        }
        val oldGeneration = AndroidMihomoPlatformBridge.telemetrySnapshot().generation
        val callback = Thread {
            runCatching { AndroidMihomoPlatformBridge.protectSocket(30) }
                .onSuccess(oldResult::set)
                .onFailure(oldFailure::set)
        }.apply { start() }

        try {
            assertTrue("old protect callback did not start", entered.await(5, TimeUnit.SECONDS))
            val transition = Thread {
                transitionStarted.countDown()
                AndroidMihomoPlatformBridge.detach(oldToken)
                AndroidMihomoPlatformBridge.attach(newToken) {
                    newDelegateCalls.incrementAndGet()
                    true
                }
                successorAttached.countDown()
            }.apply { start() }
            assertTrue("owner transition did not start", transitionStarted.await(5, TimeUnit.SECONDS))
            assertFalse(
                "successor attached while the old owner callback was still active",
                successorAttached.await(100, TimeUnit.MILLISECONDS),
            )
            release.countDown()
            callback.join(5_000)
            transition.join(5_000)
            assertFalse("old protect callback did not settle", callback.isAlive)
            assertFalse("owner transition did not settle", transition.isAlive)
            assertTrue(AndroidMihomoPlatformBridge.protectSocket(31))
            assertEquals(expectedResult, oldResult.get())
            assertEquals(expectedFailure, oldFailure.get()?.message)
            assertEquals(1, newDelegateCalls.get())

            with(AndroidMihomoPlatformBridge.telemetrySnapshot()) {
                assertTrue(attached)
                assertTrue(generation > oldGeneration)
                assertEquals(2L, attemptCount - before.attemptCount)
                assertEquals(
                    if (expectedResult == true) 2L else 1L,
                    successCount - before.successCount,
                )
                assertEquals(
                    if (expectedResult == true) 0L else 1L,
                    failureCount - before.failureCount,
                )
                assertEquals(
                    attemptCount - before.attemptCount,
                    (successCount - before.successCount) + (failureCount - before.failureCount),
                )
                assertEquals(attemptCount, successCount + failureCount)
                assertEquals(before.withoutOwnerCount, withoutOwnerCount)
            }
        } finally {
            release.countDown()
            callback.join(5_000)
            AndroidMihomoPlatformBridge.detach(oldToken)
            AndroidMihomoPlatformBridge.detach(newToken)
        }
    }
}

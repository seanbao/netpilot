package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDurableRecoveryTakeoverBarrierPolicyTest {
    @Test
    fun `acknowledgement timeout checks fixed expiry without releasing fallback early`() {
        val timeoutMs = AndroidNetpilotDirectRecoveryWorkManagerBarrier.TIMEOUT_MS
        assertEquals(121_000L, timeoutMs)
        val barrier = AndroidPlatformDirectRecoveryWorkManagerBarrier(timeoutMs)
        val releases = mutableListOf<AndroidPlatformDirectRecoveryWorkManagerBarrierRelease>()
        assertEquals(timeoutMs, barrier.activate(SESSION, nowMonotonicMs = 0))
        assertTrue(barrier.deferWithReleaseIfActive(releases::add))

        val action = AndroidPlatformDurableRecoveryTakeoverBarrierPolicy.decide(
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.NotAcknowledged,
        )

        assertEquals(
            AndroidPlatformDurableRecoveryTakeoverBarrierAction.CheckFixedExpiry,
            action,
        )
        assertFalse(apply(action, barrier, nowMonotonicMs = 30_000))
        assertTrue(barrier.isActive())
        assertTrue(releases.isEmpty())

        assertFalse(apply(action, barrier, nowMonotonicMs = timeoutMs - 1))
        assertTrue(apply(action, barrier, nowMonotonicMs = timeoutMs))
        assertFalse(barrier.isActive())
        assertEquals(
            listOf(AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Fallback),
            releases,
        )
    }

    @Test
    fun `only acknowledgement waits for Authority and every other terminal checks fixed expiry`() {
        assertEquals(
            AndroidPlatformDurableRecoveryTakeoverBarrierAction.AwaitAuthorityTerminal,
            AndroidPlatformDurableRecoveryTakeoverBarrierPolicy.decide(
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.Acknowledged,
            ),
        )

        val fixedExpiryKinds =
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.entries.filterNot {
                it == AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.Acknowledged
            }
        assertTrue(fixedExpiryKinds.isNotEmpty())
        fixedExpiryKinds.forEach { kind ->
            assertEquals(
                kind.name,
                AndroidPlatformDurableRecoveryTakeoverBarrierAction.CheckFixedExpiry,
                AndroidPlatformDurableRecoveryTakeoverBarrierPolicy.decide(kind),
            )
        }
    }

    @Test
    fun `late Authority terminal wins after soft timeout and before fixed expiry`() {
        val timeoutMs = AndroidNetpilotDirectRecoveryWorkManagerBarrier.TIMEOUT_MS
        val barrier = AndroidPlatformDirectRecoveryWorkManagerBarrier(timeoutMs)
        val releases = mutableListOf<AndroidPlatformDirectRecoveryWorkManagerBarrierRelease>()
        barrier.activate(SESSION, nowMonotonicMs = 0)
        barrier.deferWithReleaseIfActive(releases::add)

        assertFalse(
            apply(
                AndroidPlatformDurableRecoveryTakeoverBarrierPolicy.decide(
                    AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.NotAcknowledged,
                ),
                barrier,
                nowMonotonicMs = 30_000,
            ),
        )
        assertTrue(barrier.resolveTerminal(SESSION))
        assertFalse(barrier.expire(timeoutMs))
        assertEquals(
            listOf(AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Terminal),
            releases,
        )
    }

    @Test
    fun `Authority terminal and fixed expiry linearize to one release`() {
        val pool = Executors.newFixedThreadPool(2)
        try {
            repeat(100) {
                val timeoutMs = AndroidNetpilotDirectRecoveryWorkManagerBarrier.TIMEOUT_MS
                val barrier = AndroidPlatformDirectRecoveryWorkManagerBarrier(timeoutMs)
                val releases =
                    mutableListOf<AndroidPlatformDirectRecoveryWorkManagerBarrierRelease>()
                barrier.activate(SESSION, nowMonotonicMs = 0)
                barrier.deferWithReleaseIfActive { release ->
                    synchronized(releases) { releases += release }
                }
                val ready = CountDownLatch(2)
                val start = CountDownLatch(1)
                val terminal = pool.submit<Boolean> {
                    ready.countDown()
                    start.await()
                    barrier.resolveTerminal(SESSION)
                }
                val expiry = pool.submit<Boolean> {
                    ready.countDown()
                    start.await()
                    barrier.expire(timeoutMs)
                }
                assertTrue(ready.await(5, TimeUnit.SECONDS))
                start.countDown()

                assertEquals(
                    1,
                    listOf(
                        terminal.get(5, TimeUnit.SECONDS),
                        expiry.get(5, TimeUnit.SECONDS),
                    ).count { it },
                )
                assertFalse(barrier.isActive())
                assertEquals(1, synchronized(releases) { releases.size })
            }
        } finally {
            pool.shutdownNow()
        }
    }

    private companion object {
        const val SESSION = "direct-takeover"

        fun apply(
            action: AndroidPlatformDurableRecoveryTakeoverBarrierAction,
            barrier: AndroidPlatformDirectRecoveryWorkManagerBarrier,
            nowMonotonicMs: Long,
        ): Boolean = when (action) {
            AndroidPlatformDurableRecoveryTakeoverBarrierAction.AwaitAuthorityTerminal -> false
            AndroidPlatformDurableRecoveryTakeoverBarrierAction.CheckFixedExpiry ->
                barrier.expire(nowMonotonicMs)
        }
    }
}

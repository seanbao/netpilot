package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class NetpilotVpnServiceRecoveryPolicyTest {
    @Test
    fun `observed native owner keeps the Service without a standby deadline`() {
        val plan = plan(
            nowElapsed = START_ELAPSED,
            activeOwner = true,
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        )

        assertEquals(AndroidVpnServiceDurableRecoveryDecision.KeepActiveOwner, plan.decision)
        assertNull(plan.nextCheckDelayMs)
        assertNull(plan.stopDeadlineElapsedMs)
    }

    @Test
    fun `empty recovery does not initialize or invoke the native runtime`() {
        var snapshotCalls = 0

        val observation = observeDurableRecoveryOwnerWithoutActivation(
            nativeRuntimeInitialized = false,
            snapshot = {
                snapshotCalls += 1
                throw AssertionError("empty recovery must not activate native")
            },
        )

        assertSame(AndroidVpnServiceDurableOwnerObservation.Empty, observation)
        assertEquals(0, snapshotCalls)
    }

    @Test
    fun `nonterminal native obligation receives periodic checks bounded by its claim lease`() {
        val leaseUntil = START_UNIX + 40_000
        val plan = plan(
            nowElapsed = START_ELAPSED,
            tunnelPhase = AndroidTunnelSessionPhase.Active,
            obligations = listOf(
                AndroidVpnServiceDurableRecoveryNativeObligation(
                    AndroidHostCommandEffectState.Claimed,
                    leaseUntil,
                ),
            ),
        )

        assertEquals(
            AndroidVpnServiceDurableRecoveryDecision.StandbyNativeObligation,
            plan.decision,
        )
        assertEquals(250L, plan.nextCheckDelayMs)
        assertEquals(START_ELAPSED + 41_000, plan.stopDeadlineElapsedMs)

        val expired = plan(
            nowElapsed = START_ELAPSED + 41_000,
            tunnelPhase = AndroidTunnelSessionPhase.Active,
            obligations = listOf(
                AndroidVpnServiceDurableRecoveryNativeObligation(
                    AndroidHostCommandEffectState.Claimed,
                    leaseUntil,
                ),
            ),
        )
        assertEquals(
            AndroidVpnServiceDurableRecoveryDecision.FailClosedStandbyExpired,
            expired.decision,
        )
        assertNull(expired.nextCheckDelayMs)
        assertEquals(START_ELAPSED + 41_000, expired.stopDeadlineElapsedMs)
    }

    @Test
    fun `in-flight native operation remains bounded by the existing claimed lease`() {
        val leaseUntil = START_UNIX + 40_000

        val plan = AndroidVpnServiceDurableRecoveryPolicy.plan(
            standbyStartedUnixMs = START_UNIX,
            standbyStartedElapsedMs = START_ELAPSED,
            nowElapsedMs = START_ELAPSED + 10_000,
            activeOwner = false,
            nativeOperationInFlight = true,
            tunnelPhase = AndroidTunnelSessionPhase.Active,
            nativeObligations = listOf(
                AndroidVpnServiceDurableRecoveryNativeObligation(
                    AndroidHostCommandEffectState.Claimed,
                    leaseUntil,
                ),
            ),
        )

        assertEquals(
            AndroidVpnServiceDurableRecoveryDecision.StandbyNativeObligation,
            plan.decision,
        )
        assertEquals(START_ELAPSED + 41_000, plan.stopDeadlineElapsedMs)
    }

    @Test
    fun `in-flight native operation without a claimed obligation fails closed`() {
        assertThrows(IllegalArgumentException::class.java) {
            AndroidVpnServiceDurableRecoveryPolicy.plan(
                standbyStartedUnixMs = START_UNIX,
                standbyStartedElapsedMs = START_ELAPSED,
                nowElapsedMs = START_ELAPSED,
                activeOwner = false,
                nativeOperationInFlight = true,
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                nativeObligations = emptyList(),
            )
        }
    }

    @Test
    fun `late standby anchor preserves the absolute claimed lease plus grace deadline`() {
        val leaseUntil = START_UNIX + 40_000
        val early = claimedPlan(
            standbyStartedUnixMs = START_UNIX,
            standbyStartedElapsedMs = START_ELAPSED,
            nowElapsedMs = START_ELAPSED,
            leaseUntilUnixMs = leaseUntil,
        )
        val late = claimedPlan(
            standbyStartedUnixMs = START_UNIX + 25_000,
            standbyStartedElapsedMs = START_ELAPSED + 25_000,
            nowElapsedMs = START_ELAPSED + 25_000,
            leaseUntilUnixMs = leaseUntil,
        )

        assertEquals(START_ELAPSED + 41_000, early.stopDeadlineElapsedMs)
        assertEquals(early.stopDeadlineElapsedMs, late.stopDeadlineElapsedMs)
        assertEquals(250L, late.nextCheckDelayMs)
    }

    @Test
    fun `late standby entry does not restart expired claimed lease grace`() {
        val leaseUntil = START_UNIX + 40_000
        val afterAbsoluteStop = START_UNIX + 41_001
        val elapsedAfterAbsoluteStop = START_ELAPSED + 41_001

        val expired = claimedPlan(
            standbyStartedUnixMs = afterAbsoluteStop,
            standbyStartedElapsedMs = elapsedAfterAbsoluteStop,
            nowElapsedMs = elapsedAfterAbsoluteStop,
            leaseUntilUnixMs = leaseUntil,
        )

        assertEquals(
            AndroidVpnServiceDurableRecoveryDecision.FailClosedStandbyExpired,
            expired.decision,
        )
        assertNull(expired.nextCheckDelayMs)
        assertEquals(elapsedAfterAbsoluteStop, expired.stopDeadlineElapsedMs)
    }

    @Test
    fun `production native lease receives its full bounded standby plus grace`() {
        val leaseUntil = START_UNIX +
            AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_LEASE_DURATION_MS
        val beforeBoundary = plan(
            nowElapsed = START_ELAPSED +
                AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_LEASE_DURATION_MS,
            obligations = listOf(
                AndroidVpnServiceDurableRecoveryNativeObligation(
                    AndroidHostCommandEffectState.Claimed,
                    leaseUntil,
                ),
            ),
        )

        assertEquals(
            AndroidVpnServiceDurableRecoveryDecision.StandbyNativeObligation,
            beforeBoundary.decision,
        )
        assertEquals(
            START_ELAPSED +
                AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_LEASE_DURATION_MS +
                AndroidVpnServiceDurableRecoveryPolicy.CLAIM_LEASE_GRACE_MS,
            beforeBoundary.stopDeadlineElapsedMs,
        )

        val atBoundary = plan(
            nowElapsed = START_ELAPSED +
                AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_LEASE_DURATION_MS +
                AndroidVpnServiceDurableRecoveryPolicy.CLAIM_LEASE_GRACE_MS,
            obligations = listOf(
                AndroidVpnServiceDurableRecoveryNativeObligation(
                    AndroidHostCommandEffectState.Claimed,
                    leaseUntil,
                ),
            ),
        )
        assertEquals(
            AndroidVpnServiceDurableRecoveryDecision.FailClosedStandbyExpired,
            atBoundary.decision,
        )
    }

    @Test
    fun `Ready to Claimed transition preserves the claim absolute lease after standby entry`() {
        val claimDelayMs = 4_000L
        val leaseUntil = START_UNIX + claimDelayMs +
            AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_LEASE_DURATION_MS

        val claimed = claimedPlan(
            standbyStartedUnixMs = START_UNIX,
            standbyStartedElapsedMs = START_ELAPSED,
            nowElapsedMs = START_ELAPSED + claimDelayMs,
            leaseUntilUnixMs = leaseUntil,
        )

        assertEquals(
            START_ELAPSED + claimDelayMs +
                AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_LEASE_DURATION_MS +
                AndroidVpnServiceDurableRecoveryPolicy.CLAIM_LEASE_GRACE_MS,
            claimed.stopDeadlineElapsedMs,
        )
    }

    @Test
    fun `corrupt far-future claimed lease remains capped by the validated global bound`() {
        listOf(
            START_UNIX + AndroidVpnServiceDurableRecoveryPolicy
                .MAX_NATIVE_OBLIGATION_STANDBY_MS + 10_000,
            Long.MAX_VALUE,
        ).forEach { leaseUntil ->
            val bounded = claimedPlan(
                standbyStartedUnixMs = START_UNIX,
                standbyStartedElapsedMs = START_ELAPSED,
                nowElapsedMs = START_ELAPSED,
                leaseUntilUnixMs = leaseUntil,
            )

            assertEquals(
                START_ELAPSED + AndroidVpnServiceDurableRecoveryPolicy
                    .MAX_NATIVE_OBLIGATION_STANDBY_MS,
                bounded.stopDeadlineElapsedMs,
            )
        }
    }

    @Test
    fun `Ready native obligation has a fixed bound and cannot extend itself on every poll`() {
        val obligation = AndroidVpnServiceDurableRecoveryNativeObligation(
            AndroidHostCommandEffectState.Ready,
            null,
        )
        val first = plan(
            nowElapsed = START_ELAPSED,
            obligations = listOf(obligation),
        )
        val later = plan(
            nowElapsed = START_ELAPSED + 4_900,
            obligations = listOf(obligation),
        )

        assertEquals(START_ELAPSED + 5_000, first.stopDeadlineElapsedMs)
        assertEquals(first.stopDeadlineElapsedMs, later.stopDeadlineElapsedMs)
        assertEquals(100L, later.nextCheckDelayMs)
    }

    @Test
    fun `Ready and runtime rebuild grace begin at actual standby entry`() {
        val actualEntryUnixMs = START_UNIX + 30_000
        val actualEntryElapsedMs = START_ELAPSED + 30_000
        val ready = AndroidVpnServiceDurableRecoveryPolicy.plan(
            standbyStartedUnixMs = actualEntryUnixMs,
            standbyStartedElapsedMs = actualEntryElapsedMs,
            nowElapsedMs = actualEntryElapsedMs,
            activeOwner = false,
            tunnelPhase = null,
            nativeObligations = listOf(
                AndroidVpnServiceDurableRecoveryNativeObligation(
                    AndroidHostCommandEffectState.Ready,
                    null,
                ),
            ),
        )
        val rebuild = AndroidVpnServiceDurableRecoveryPolicy.plan(
            standbyStartedUnixMs = actualEntryUnixMs,
            standbyStartedElapsedMs = actualEntryElapsedMs,
            nowElapsedMs = actualEntryElapsedMs,
            activeOwner = false,
            tunnelPhase = AndroidTunnelSessionPhase.Active,
            nativeObligations = emptyList(),
        )

        assertEquals(
            actualEntryElapsedMs + AndroidVpnServiceDurableRecoveryPolicy
                .READY_OBLIGATION_STANDBY_MS,
            ready.stopDeadlineElapsedMs,
        )
        assertEquals(
            actualEntryElapsedMs + AndroidVpnServiceDurableRecoveryPolicy
                .RUNTIME_REBUILD_STANDBY_MS,
            rebuild.stopDeadlineElapsedMs,
        )
    }

    @Test
    fun `standby anchor owner freezes both clocks exactly once under contention`() {
        val unixCalls = AtomicInteger()
        val elapsedCalls = AtomicInteger()
        val owner = AndroidVpnServiceDurableRecoveryStandbyAnchorOwner(
            unixClock = {
                unixCalls.incrementAndGet()
                START_UNIX
            },
            elapsedClock = {
                elapsedCalls.incrementAndGet()
                START_ELAPSED
            },
        )
        val start = CountDownLatch(1)
        val executor = Executors.newFixedThreadPool(4)
        try {
            val results = (1..16).map {
                executor.submit<AndroidVpnServiceDurableRecoveryStandbyAnchor> {
                    check(start.await(5, TimeUnit.SECONDS))
                    owner.freezeAtStandbyEntry()
                }
            }
            start.countDown()
            val anchors = results.map { it.get(5, TimeUnit.SECONDS) }

            anchors.forEach { assertSame(anchors.first(), it) }
            assertSame(anchors.first(), owner.requireFrozen())
            assertEquals(1, unixCalls.get())
            assertEquals(1, elapsedCalls.get())
        } finally {
            executor.shutdownNow()
        }
    }

    @Test
    fun `standby anchor samples monotonic before wall clock`() {
        val samples = mutableListOf<String>()
        val owner = AndroidVpnServiceDurableRecoveryStandbyAnchorOwner(
            unixClock = {
                samples += "wall"
                START_UNIX + 1_000
            },
            elapsedClock = {
                samples += "monotonic"
                START_ELAPSED
            },
        )

        val anchor = owner.freezeAtStandbyEntry()
        val plan = claimedPlan(
            standbyStartedUnixMs = anchor.enteredUnixMs,
            standbyStartedElapsedMs = anchor.enteredElapsedMs,
            nowElapsedMs = anchor.enteredElapsedMs,
            leaseUntilUnixMs = START_UNIX + 40_000,
        )

        assertEquals(listOf("monotonic", "wall"), samples)
        assertEquals(START_ELAPSED + 40_000, plan.stopDeadlineElapsedMs)
    }

    @Test
    fun `wall clock rollback cannot extend a Ready standby beyond monotonic deadline`() {
        val obligation = AndroidVpnServiceDurableRecoveryNativeObligation(
            AndroidHostCommandEffectState.Ready,
            null,
        )

        val expired = AndroidVpnServiceDurableRecoveryPolicy.plan(
            standbyStartedUnixMs = START_UNIX,
            standbyStartedElapsedMs = START_ELAPSED,
            nowElapsedMs = START_ELAPSED + 5_000,
            activeOwner = false,
            tunnelPhase = null,
            nativeObligations = listOf(obligation),
        )

        assertEquals(
            AndroidVpnServiceDurableRecoveryDecision.FailClosedStandbyExpired,
            expired.decision,
        )
        assertEquals(START_ELAPSED + 5_000, expired.stopDeadlineElapsedMs)
    }

    @Test
    fun `expired standby version churn exhausts one bounded rebase budget`() {
        (1..DURABLE_STANDBY_EXPIRATION_REBASES).forEach { completed ->
            assertTrue(shouldRetryDurableStandbyExpirationRebase(completed))
        }
        assertEquals(
            false,
            shouldRetryDurableStandbyExpirationRebase(
                DURABLE_STANDBY_EXPIRATION_REBASES + 1,
            ),
        )
        assertThrows(IllegalArgumentException::class.java) {
            shouldRetryDurableStandbyExpirationRebase(0)
        }
    }

    @Test
    fun `Active Authority without owner or native effect waits only for durable rebuild transition`() {
        val pending = plan(
            nowElapsed = START_ELAPSED,
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        )
        assertEquals(
            AndroidVpnServiceDurableRecoveryDecision.StandbyRuntimeRebuild,
            pending.decision,
        )
        assertEquals(250L, pending.nextCheckDelayMs)
        assertEquals(START_ELAPSED + 2_000, pending.stopDeadlineElapsedMs)

        val expired = plan(
            nowElapsed = START_ELAPSED + 2_000,
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        )
        assertEquals(
            AndroidVpnServiceDurableRecoveryDecision.FailClosedStandbyExpired,
            expired.decision,
        )
    }

    @Test
    fun `owner-free Stopped empty and permission-only Authority safely stop`() {
        listOf(
            null,
            AndroidTunnelSessionPhase.Stopped,
            AndroidTunnelSessionPhase.PendingPermission,
        ).forEach { phase ->
            val plan = plan(nowElapsed = START_ELAPSED, tunnelPhase = phase)
            assertEquals(
                AndroidVpnServiceDurableRecoveryDecision.StopOwnerFreeAuthority,
                plan.decision,
            )
            assertNull(plan.nextCheckDelayMs)
            assertNull(plan.stopDeadlineElapsedMs)
        }
    }

    @Test
    fun `terminal effects cannot masquerade as recovery obligations`() {
        assertThrows(IllegalArgumentException::class.java) {
            AndroidVpnServiceDurableRecoveryNativeObligation(
                AndroidHostCommandEffectState.Succeeded,
                null,
            )
        }
    }

    private fun plan(
        nowElapsed: Long,
        activeOwner: Boolean = false,
        tunnelPhase: AndroidTunnelSessionPhase? = null,
        obligations: List<AndroidVpnServiceDurableRecoveryNativeObligation> = emptyList(),
    ): AndroidVpnServiceDurableRecoveryPlan = AndroidVpnServiceDurableRecoveryPolicy.plan(
        standbyStartedUnixMs = START_UNIX,
        standbyStartedElapsedMs = START_ELAPSED,
        nowElapsedMs = nowElapsed,
        activeOwner = activeOwner,
        tunnelPhase = tunnelPhase,
        nativeObligations = obligations,
    )

    private fun claimedPlan(
        standbyStartedUnixMs: Long,
        standbyStartedElapsedMs: Long,
        nowElapsedMs: Long,
        leaseUntilUnixMs: Long,
    ): AndroidVpnServiceDurableRecoveryPlan = AndroidVpnServiceDurableRecoveryPolicy.plan(
        standbyStartedUnixMs = standbyStartedUnixMs,
        standbyStartedElapsedMs = standbyStartedElapsedMs,
        nowElapsedMs = nowElapsedMs,
        activeOwner = false,
        tunnelPhase = AndroidTunnelSessionPhase.Active,
        nativeObligations = listOf(
            AndroidVpnServiceDurableRecoveryNativeObligation(
                AndroidHostCommandEffectState.Claimed,
                leaseUntilUnixMs,
            ),
        ),
    )

    private companion object {
        const val START_UNIX = 1_000_000L
        const val START_ELAPSED = 25_000L
    }
}

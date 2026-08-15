package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDurableRecoveryDeadlineWatchdogTest {
    @Test
    fun `direct priority applies only before composition and WorkManager own process ingress`() {
        listOf(
            Triple(false, false, true),
            Triple(false, true, false),
            Triple(true, false, false),
            Triple(true, true, false),
        ).forEach { (compositionAlreadyOwned, workManagerInitialized, expected) ->
            assertEquals(
                expected,
                AndroidPlatformDirectRecoveryPriorityAdmissionPolicy.shouldActivateBarrier(
                    compositionAlreadyOwned = compositionAlreadyOwned,
                    workManagerInitialized = workManagerInitialized,
                ),
            )
        }
    }

    @Test
    fun `arm confirms two independent initial batons`() {
        val port = RecordingDeadlinePort()
        val owner = AndroidPlatformDurableRecoveryDeadlineOwner(port) { TOKEN_ONE }

        assertEquals(TOKEN_ONE, owner.arm())
        assertEquals(
            listOf(
                schedule(AndroidPlatformDurableRecoveryDeadlineSlot.A, TOKEN_ONE, 1, 20_000),
                schedule(AndroidPlatformDurableRecoveryDeadlineSlot.B, TOKEN_ONE, 2, 40_000),
            ),
            port.schedules,
        )
    }

    @Test
    fun `cold process adopts newest ordinal and rejects a batched older callback`() {
        val port = RecordingDeadlinePort()
        val owner = AndroidPlatformDurableRecoveryDeadlineOwner(port) { TOKEN_ONE }

        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineAdmission(true, true),
            owner.acceptAndRearm(
                AndroidPlatformDurableRecoveryDeadlineSlot.B,
                baton(TOKEN_ONE, 2),
            ),
        )
        assertEquals(
            schedule(AndroidPlatformDurableRecoveryDeadlineSlot.A, TOKEN_ONE, 3, 20_000),
            port.schedules.single(),
        )
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineAdmission(false, false),
            owner.acceptAndRearm(
                AndroidPlatformDurableRecoveryDeadlineSlot.A,
                baton(TOKEN_ONE, 1),
            ),
        )
        assertEquals(1, port.schedules.size)
    }

    @Test
    fun `new arm fences stale callback schedule and cancel`() {
        val port = RecordingDeadlinePort()
        val tokens = ArrayDeque(listOf(TOKEN_ONE, TOKEN_TWO))
        val owner = AndroidPlatformDurableRecoveryDeadlineOwner(port) { tokens.removeFirst() }

        owner.arm()
        owner.arm()
        val beforeStale = port.schedules.size

        assertFalse(
            owner.acceptAndRearm(
                AndroidPlatformDurableRecoveryDeadlineSlot.A,
                baton(TOKEN_ONE, 3),
            ).accepted,
        )
        assertFalse(owner.cancelIfCurrent(TOKEN_ONE))
        assertEquals(beforeStale, port.schedules.size)
        assertTrue(owner.cancelIfCurrent(TOKEN_TWO))
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineSlot.entries.toList(),
            port.cancellations.takeLast(2),
        )
    }

    @Test
    fun `partial initial arm retains the confirmed anchor as the current recovery chain`() {
        val port = RecordingDeadlinePort(failScheduleNumber = 2)
        val owner = AndroidPlatformDurableRecoveryDeadlineOwner(port) { TOKEN_ONE }

        assertThrows(IllegalStateException::class.java) { owner.arm() }
        assertTrue(port.cancellations.isEmpty())
        assertTrue(owner.cancelIfCurrent(TOKEN_ONE))
        assertEquals(AndroidPlatformDurableRecoveryDeadlineSlot.entries.toList(), port.cancellations)
    }

    @Test
    fun `failed replacement redundancy fences the old token and preserves the new anchor`() {
        val port = RecordingDeadlinePort()
        val tokens = ArrayDeque(listOf(TOKEN_ONE, TOKEN_TWO))
        val owner = AndroidPlatformDurableRecoveryDeadlineOwner(port) { tokens.removeFirst() }

        owner.arm()
        port.failScheduleNumber = 4
        assertThrows(IllegalStateException::class.java) { owner.arm() }

        assertFalse(
            owner.acceptAndRearm(
                AndroidPlatformDurableRecoveryDeadlineSlot.A,
                baton(TOKEN_ONE, 3),
            ).accepted,
        )
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineAdmission(true, true),
            owner.acceptAndRearm(
                AndroidPlatformDurableRecoveryDeadlineSlot.A,
                baton(TOKEN_TWO, 1),
            ),
        )
        assertTrue(port.cancellations.isEmpty())
    }

    @Test
    fun `failed rolling rearm leaves the same baton retryable`() {
        listOf(false, true).forEach { throws ->
            val port = RecordingDeadlinePort(
                failScheduleNumber = if (throws) null else 1,
                throwScheduleNumber = if (throws) 1 else null,
            )
            val owner = AndroidPlatformDurableRecoveryDeadlineOwner(port) { TOKEN_ONE }

            assertEquals(
                AndroidPlatformDurableRecoveryDeadlineAdmission(true, false),
                owner.acceptAndRearm(
                    AndroidPlatformDurableRecoveryDeadlineSlot.A,
                    baton(TOKEN_ONE, 1),
                ),
            )
            assertEquals(
                AndroidPlatformDurableRecoveryDeadlineAdmission(true, true),
                owner.acceptAndRearm(
                    AndroidPlatformDurableRecoveryDeadlineSlot.A,
                    baton(TOKEN_ONE, 1),
                ),
            )
        }
    }

    @Test
    fun `completion and stop have exclusive framework finish ownership`() {
        val finishes = mutableListOf<Any>()
        val owner = AndroidPlatformDurableRecoveryDeadlineCompletionOwner<Any>()
        val retryKey = Any()
        val retryTicket = owner.register(retryKey, rescheduleOnStop = true)

        assertTrue(owner.stop(retryKey))
        assertFalse(owner.complete(retryKey, retryTicket) { finishes += retryKey })
        assertTrue(finishes.isEmpty())

        val stoppedKey = Any()
        owner.register(stoppedKey, rescheduleOnStop = false)
        assertFalse(owner.stop(stoppedKey))

        val completedKey = Any()
        val completedTicket = owner.register(completedKey, rescheduleOnStop = false)
        assertTrue(owner.complete(completedKey, completedTicket) { finishes += completedKey })
        assertFalse(owner.abandon(completedKey))
        assertFalse(owner.complete(completedKey, completedTicket) { finishes += completedKey })
        assertEquals(listOf(completedKey), finishes)
    }

    @Test
    fun `framework stop matches a separately decoded baton and suppresses side effects`() {
        val owner = AndroidPlatformDurableRecoveryDeadlineCompletionOwner<
            AndroidPlatformDurableRecoveryDeadlineBaton
            >()
        val startBaton = baton(TOKEN_ONE, 1)
        val stopBaton = baton(TOKEN_ONE, 1)
        var sideEffects = 0
        val ticket = owner.register(startBaton, rescheduleOnStop = false)

        assertFalse(owner.stop(stopBaton))
        assertFalse(owner.complete(startBaton, ticket) { sideEffects += 1 })
        assertEquals(0, sideEffects)
    }

    @Test
    fun `live policy replaces only the process that still owns expired native work`() {
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineLiveDecision.Converged,
            AndroidPlatformDurableRecoveryDeadlineLivePolicy.decide(emptyList(), OWNER, 100),
        )
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineLiveDecision.YieldToLiveOwner,
            AndroidPlatformDurableRecoveryDeadlineLivePolicy.decide(
                listOf(obligation(AndroidHostCommandEffectState.Ready)),
                OWNER,
                100,
            ),
        )
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineLiveDecision.YieldToLiveOwner,
            AndroidPlatformDurableRecoveryDeadlineLivePolicy.decide(
                listOf(
                    obligation(
                        AndroidHostCommandEffectState.Claimed,
                        leaseOwner = OWNER,
                        leaseUntilUnixMs = 101,
                    ),
                ),
                OWNER,
                100,
            ),
        )
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineLiveDecision.ReplaceCurrentProcess,
            AndroidPlatformDurableRecoveryDeadlineLivePolicy.decide(
                listOf(
                    obligation(
                        AndroidHostCommandEffectState.Claimed,
                        leaseOwner = OWNER,
                        leaseUntilUnixMs = 100,
                    ),
                ),
                OWNER,
                100,
            ),
        )
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineLiveDecision.ReplaceCurrentProcess,
            AndroidPlatformDurableRecoveryDeadlineLivePolicy.decide(
                listOf(
                    obligation(
                        AndroidHostCommandEffectState.Unknown,
                        leaseOwner = OWNER,
                        leaseUntilUnixMs = 100,
                    ),
                ),
                OWNER,
                100,
            ),
        )
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineLiveDecision.Recover,
            AndroidPlatformDurableRecoveryDeadlineLivePolicy.decide(
                listOf(
                    obligation(
                        AndroidHostCommandEffectState.Claimed,
                        leaseOwner = FOREIGN_OWNER,
                        leaseUntilUnixMs = 100,
                    ),
                    obligation(AndroidHostCommandEffectState.Unknown),
                ),
                OWNER,
                100,
            ),
        )
    }

    @Test
    fun `local deadline replaces an expired current-process claim without JobService delivery`() {
        var now = 1_000L
        var replacements = 0
        val scheduler = RecordingLocalDeadlineScheduler()
        val owner = AndroidPlatformDurableRecoveryLocalDeadlineOwner(
            clock = { now },
            scheduler = scheduler,
            snapshot = {
                AndroidPlatformDurableRecoveryLocalDeadlineSnapshot(
                    obligations = listOf(
                        obligation(
                            AndroidHostCommandEffectState.Claimed,
                            leaseOwner = OWNER,
                            leaseUntilUnixMs = 2_000L,
                        ),
                    ),
                    currentLeaseOwner = OWNER,
                )
            },
            replaceCurrentProcess = { replacements += 1 },
        )

        owner.arm(localRequest(leaseUntilUnixMs = 2_000L))
        assertEquals(listOf(2_000L), scheduler.activeDelays())

        now = 3_000L
        scheduler.runNext()

        assertEquals(1, replacements)
        assertTrue(scheduler.activeDelays().isEmpty())
    }

    @Test
    fun `local deadline rechecks a clock that has not reached the exact lease`() {
        var now = 1_000L
        var replacements = 0
        val scheduler = RecordingLocalDeadlineScheduler()
        val owner = AndroidPlatformDurableRecoveryLocalDeadlineOwner(
            clock = { now },
            scheduler = scheduler,
            snapshot = {
                AndroidPlatformDurableRecoveryLocalDeadlineSnapshot(
                    obligations = listOf(
                        obligation(
                            AndroidHostCommandEffectState.Claimed,
                            leaseOwner = OWNER,
                            leaseUntilUnixMs = 2_000L,
                        ),
                    ),
                    currentLeaseOwner = OWNER,
                )
            },
            replaceCurrentProcess = { replacements += 1 },
        )

        owner.arm(localRequest(leaseUntilUnixMs = 2_000L))
        now = 1_500L
        scheduler.runNext()

        assertEquals(0, replacements)
        assertEquals(listOf(1_500L), scheduler.activeDelays())

        now = 3_000L
        scheduler.runNext()
        assertEquals(1, replacements)
    }

    @Test
    fun `new local attempt cancels its older timer and converged authority is a no-op`() {
        var now = 1_000L
        var replacements = 0
        val scheduler = RecordingLocalDeadlineScheduler()
        val owner = AndroidPlatformDurableRecoveryLocalDeadlineOwner(
            clock = { now },
            scheduler = scheduler,
            snapshot = {
                AndroidPlatformDurableRecoveryLocalDeadlineSnapshot(
                    obligations = emptyList(),
                    currentLeaseOwner = OWNER,
                )
            },
            replaceCurrentProcess = { replacements += 1 },
        )

        owner.arm(localRequest(leaseUntilUnixMs = 2_000L))
        owner.arm(localRequest(nextAttempt = 2L, leaseUntilUnixMs = 3_000L))

        assertEquals(listOf(3_000L), scheduler.activeDelays())
        now = 4_000L
        scheduler.runNext()
        assertEquals(0, replacements)
    }

    private class RecordingDeadlinePort(
        var failScheduleNumber: Int? = null,
        private val throwScheduleNumber: Int? = null,
    ) : AndroidPlatformDurableRecoveryDeadlineJobPort {
        val schedules = mutableListOf<AndroidPlatformDurableRecoveryDeadlineSchedule>()
        val cancellations = mutableListOf<AndroidPlatformDurableRecoveryDeadlineSlot>()

        override fun schedule(request: AndroidPlatformDurableRecoveryDeadlineSchedule): Boolean {
            schedules += request
            if (schedules.size == throwScheduleNumber) {
                throw IllegalStateException("schedule failed")
            }
            return schedules.size != failScheduleNumber
        }

        override fun cancel(slot: AndroidPlatformDurableRecoveryDeadlineSlot) {
            cancellations += slot
        }
    }

    private class RecordingLocalDeadlineScheduler :
        AndroidPlatformDurableRecoveryLocalDeadlineScheduler {
        private data class Task(
            val delayMs: Long,
            val action: () -> Unit,
            var cancelled: Boolean = false,
        )

        private val tasks = mutableListOf<Task>()

        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidPlatformDurableRecoveryLocalDeadlineHandle {
            val task = Task(delayMs, action)
            tasks += task
            return AndroidPlatformDurableRecoveryLocalDeadlineHandle {
                task.cancelled = true
            }
        }

        fun activeDelays(): List<Long> = tasks
            .filterNot(Task::cancelled)
            .map(Task::delayMs)

        fun runNext() {
            val task = tasks.first { candidate -> !candidate.cancelled }
            task.cancelled = true
            task.action()
        }
    }

    private companion object {
        const val TOKEN_ONE = "11111111-1111-4111-8111-111111111111"
        const val TOKEN_TWO = "22222222-2222-4222-8222-222222222222"
        const val OWNER = "android-durable-host:pe1:" +
            "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
        const val FOREIGN_OWNER = "android-durable-host:pe1:" +
            "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"

        fun baton(token: String, ordinal: Long) =
            AndroidPlatformDurableRecoveryDeadlineBaton(token, ordinal)

        fun schedule(
            slot: AndroidPlatformDurableRecoveryDeadlineSlot,
            token: String,
            ordinal: Long,
            delayMs: Long,
        ) = AndroidPlatformDurableRecoveryDeadlineSchedule(
            slot = slot,
            baton = baton(token, ordinal),
            delayMs = delayMs,
        )

        fun obligation(
            state: AndroidHostCommandEffectState,
            leaseOwner: String? = null,
            leaseUntilUnixMs: Long? = null,
        ) = AndroidPlatformDurableRecoveryObligation(
            effectID = "e1:0123456789abcdef0123456789abcdef",
            kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
            state = state,
            attempt = 1,
            leaseOwner = leaseOwner,
            leaseUntilUnixMs = leaseUntilUnixMs,
        )

        fun localRequest(
            nextAttempt: Long = 1L,
            leaseUntilUnixMs: Long,
        ) = AndroidPlatformDurableRecoveryWakeArmRequest(
            effectID = "e1:0123456789abcdef0123456789abcdef",
            kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
            nextAttempt = nextAttempt,
            leaseUntilUnixMs = leaseUntilUnixMs,
        )
    }
}

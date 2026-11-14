package app.netpilot.android

import java.net.SocketTimeoutException
import java.util.concurrent.RejectedExecutionException

/** Captured cheaply on receipt. Native preparation on the worker verifies this exact TUN again. */
internal fun interface AndroidWakeRecoverySession {
    fun prepareCutoff(): (() -> Int)?
}

internal class AndroidPowerWakeSelfHealCoordinator(
    private val elapsedRealtimeMs: () -> Long,
    private val uptimeMs: () -> Long,
    private val isDeviceIdle: () -> Boolean,
    private val scheduler: AndroidUnderlayRetryScheduler,
    private val captureWakeRecovery: () -> AndroidWakeRecoverySession?,
    private val isSessionLive: () -> Boolean,
    private val recordEvent: (String) -> Unit,
) {
    private data class ScreenOff(val elapsed: Long, val uptime: Long)
    private class Recovery(
        val reason: String, val sleepMs: Long, val suspendGapMs: Long, val session: AndroidWakeRecoverySession,
    ) {
        var attempts = 0
        var close: (() -> Int)? = null
    }

    private var screenOff: ScreenOff? = null
    private var sawIdle = isDeviceIdle()
    private var retired = false
    private var lastRecoveryMs: Long? = null
    private var pending: Recovery? = null
    private var ticket: AndroidUnderlayRetryCancellation? = null

    @Synchronized fun onDeviceIdleModeChanged(isIdle: Boolean = isDeviceIdle()) {
        if (retired) return
        val exited = sawIdle && !isIdle
        sawIdle = isIdle
        if (exited) wake(dozeExit = true)
    }

    @Synchronized fun onScreenOff() {
        if (!retired && screenOff == null) screenOff = ScreenOff(elapsedRealtimeMs(), uptimeMs())
    }

    @Synchronized fun onScreenOn() = wake(dozeExit = false)
    @Synchronized fun onUserPresent() = wake(dozeExit = false)

    private fun wake(dozeExit: Boolean) {
        if (retired) return
        val now = elapsedRealtimeMs()
        val off = screenOff
        if (!dozeExit) screenOff = null
        val sleep = off?.let { (now - it.elapsed).coerceAtLeast(0L) } ?: 0L
        val gap = off?.let { (sleep - (uptimeMs() - it.uptime)).coerceAtLeast(0L) } ?: 0L
        if (!dozeExit && sleep < 10 * 60_000L && gap < 60_000L) return
        if (lastRecoveryMs?.let { now - it < COOLDOWN_MS } == true || !isSessionLive()) return
        val session = captureWakeRecovery() ?: return
        // A retry timer can itself sleep overnight. Its old cutoff cannot cover later flows.
        ticket?.cancel()
        val work = Recovery(if (dozeExit) "doze_exit" else "screen_wake", sleep, gap, session)
        pending = work
        lastRecoveryMs = now
        schedule(work, 0L)
    }

    private fun schedule(work: Recovery, delay: Long) {
        try {
            ticket = scheduler.schedule(delay) { recover(work) }
        } catch (_: RejectedExecutionException) {
            pending = null
            ticket = null
            lastRecoveryMs = null
        }
    }

    private fun recover(work: Recovery) {
        synchronized(this) {
            if (pending !== work) return
            ticket = null
            if (!isSessionLive()) {
                pending = null
                return
            }
            work.attempts++
        }
        // Both preparation and the bounded wait for tracked sockets happen off the broadcast thread.
        val result = runCatching {
            if (work.attempts == 1) work.close = work.session.prepareCutoff()
            work.close?.invoke()
        }
        synchronized(this) {
            if (pending !== work) return
            val count = result.getOrNull()
            val incomplete = count == -1 || result.exceptionOrNull() is SocketTimeoutException
            val retry = incomplete && work.attempts < AndroidUnderlaySelfHealCoordinator.MAX_ATTEMPTS
            val outcome = when {
                retry -> "pending attempt=${work.attempts}"
                incomplete -> "retry_exhausted"
                result.isFailure -> "failed"
                count == null -> "unavailable"
                else -> "ok closed=$count"
            }
            if (isSessionLive()) {
                recordEvent("underlay_wake_self_heal_triggered reason=${work.reason} sleep_ms=${work.sleepMs} suspend_gap_ms=${work.suspendGapMs} result=$outcome")
                if (retry) {
                    schedule(work, AndroidUnderlaySelfHealCoordinator.RETRY_BASE_MS shl (work.attempts - 1))
                    return
                }
            }
            pending = null
        }
    }

    @Synchronized fun retire() {
        retired = true
        screenOff = null
        pending = null
        ticket?.cancel()
        ticket = null
    }

    private companion object { const val COOLDOWN_MS = 15_000L }
}

package app.netpilot.android

import android.annotation.SuppressLint
import android.content.SharedPreferences

internal data class AndroidMainThreadWatchdogSample(
    val generation: Long,
    val sequence: Long,
    val sentAt: Long,
)

internal class AndroidMainThreadWatchdog(
    private val prefs: SharedPreferences,
    private val mainThreadPoster: (Runnable) -> Unit,
    private val stackProvider: () -> Array<StackTraceElement>,
    private val nowMs: () -> Long = { System.currentTimeMillis() },
    private val stallMs: Long = STALL_MS,
    private val persistIntervalMs: Long = STALL_PERSIST_INTERVAL_MS,
    private val stackFrameLimit: Int = STACK_FRAME_LIMIT,
) {
    private data class RuntimeState(
        val generation: Long = 0L,
        val started: Boolean = false,
        val sessionStartedAt: Long = 0L,
        val outstandingSample: AndroidMainThreadWatchdogSample? = null,
        val lastPingAt: Long = 0L,
        val lastAckAt: Long = 0L,
        val lastLagMs: Long = 0L,
        val maxLagMs: Long = 0L,
        val lastPersistedStallAt: Long = 0L,
    )

    private val lifecycleLock = Any()
    private var state = RuntimeState()
    private var sequence = 0L

    fun start(): Boolean = synchronized(lifecycleLock) {
        if (state.started) {
            return@synchronized false
        }
        val now = nowMs()
        state = state.copy(
            generation = nextGeneration(state.generation),
            started = true,
            sessionStartedAt = now,
            outstandingSample = null,
            lastPingAt = 0L,
            lastAckAt = now,
            lastLagMs = 0L,
        )
        true
    }

    fun stop() = synchronized(lifecycleLock) {
        if (!state.started) {
            return@synchronized
        }
        state = state.copy(
            generation = nextGeneration(state.generation),
            started = false,
            outstandingSample = null,
        )
    }

    fun sessionStartedAt(): Long = synchronized(lifecycleLock) {
        state.sessionStartedAt
    }

    fun sample(): AndroidMainThreadWatchdogSample? {
        var previousLastPingAt = 0L
        val sample = synchronized(lifecycleLock) {
            val current = state
            if (!current.started || current.outstandingSample != null) {
                return@synchronized null
            }
            sequence = nextSequence(sequence)
            val sentAt = nowMs()
            previousLastPingAt = current.lastPingAt
            AndroidMainThreadWatchdogSample(
                generation = current.generation,
                sequence = sequence,
                sentAt = sentAt,
            ).also { nextSample ->
                state = current.copy(
                    outstandingSample = nextSample,
                    lastPingAt = sentAt,
                )
            }
        } ?: return null

        try {
            mainThreadPoster(
                Runnable {
                    acknowledge(sample)
                },
            )
        } catch (failure: Throwable) {
            synchronized(lifecycleLock) {
                val current = state
                if (
                    current.started &&
                    current.generation == sample.generation &&
                    current.outstandingSample === sample
                ) {
                    state = current.copy(
                        outstandingSample = null,
                        lastPingAt = previousLastPingAt,
                    )
                }
            }
            throw failure
        }
        return sample
    }

    // Keep the platform Editor API here; watchdog persistence has no KTX dependency.
    @SuppressLint("UseKtx")
    fun persistStallIfUnacked(sample: AndroidMainThreadWatchdogSample): Boolean =
        synchronized(lifecycleLock) {
            val current = state
            if (
                !current.started ||
                current.generation != sample.generation ||
                current.outstandingSample !== sample
            ) {
                return@synchronized false
            }
            val now = nowMs()
            val lagMs = (now - sample.sentAt).coerceAtLeast(0L)
            if (lagMs < stallMs) {
                return@synchronized false
            }
            val previousPersistedAt = current.lastPersistedStallAt
            if (previousPersistedAt > 0L && now - previousPersistedAt < persistIntervalMs) {
                return@synchronized false
            }
            val maxLagMs = maxOf(current.maxLagMs, lagMs)
            val stallCount = prefs.getLong(STALL_COUNT, 0L) + 1L
            val maxLag = maxOf(prefs.getLong(MAX_LAG_MS, 0L), maxLagMs)
            prefs.edit()
                .putLong(LAST_STALL_AT, now)
                .putLong(LAST_STALL_LAG_MS, lagMs)
                .putLong(MAX_LAG_MS, maxLag)
                .putLong(STALL_COUNT, stallCount)
                .putString(LAST_STALL_STACK, stackSummary())
                .apply()
            state = current.copy(
                maxLagMs = maxLagMs,
                lastPersistedStallAt = now,
            )
            true
        }

    fun snapshot(): AndroidMainLooperSnapshot {
        val now = nowMs()
        val current = synchronized(lifecycleLock) { state }
        val pendingSample = current.outstandingSample.takeIf { current.started }
        return AndroidMainLooperSnapshot(
            sessionStartedUnixMs = current.sessionStartedAt.takeIf { it > 0 },
            lastPingUnixMs = current.lastPingAt.takeIf { it > 0 },
            lastAckUnixMs = current.lastAckAt.takeIf { it > 0 },
            pending = pendingSample != null,
            pendingLagMs = pendingSample?.let { (now - it.sentAt).coerceAtLeast(0) } ?: 0,
            lastLagMs = current.lastLagMs.coerceAtLeast(0),
            maxLagMs = maxOf(current.maxLagMs, prefs.getLong(MAX_LAG_MS, 0L)).coerceAtLeast(0),
            stallCount = prefs.getLong(STALL_COUNT, 0L).coerceAtLeast(0),
            lastStallUnixMs = prefs.getLong(LAST_STALL_AT, 0L).takeIf { it > 0 },
            lastStallLagMs = prefs.getLong(LAST_STALL_LAG_MS, 0L).coerceAtLeast(0),
            lastStallStack = prefs.getString(LAST_STALL_STACK, "")
                ?.takeIf(String::isNotBlank),
        )
    }

    private fun acknowledge(sample: AndroidMainThreadWatchdogSample) = synchronized(lifecycleLock) {
        val current = state
        if (
            !current.started ||
            current.generation != sample.generation ||
            current.outstandingSample !== sample
        ) {
            return@synchronized
        }
        val ackAt = nowMs()
        val lagMs = (ackAt - sample.sentAt).coerceAtLeast(0L)
        state = current.copy(
            outstandingSample = null,
            lastAckAt = ackAt,
            lastLagMs = lagMs,
            maxLagMs = maxOf(current.maxLagMs, lagMs),
        )
    }

    private fun stackSummary(): String =
        stackProvider()
            .take(stackFrameLimit)
            .joinToString(" | ") { frame ->
                "${frame.className}.${frame.methodName}(${frame.fileName ?: "Unknown"}:${frame.lineNumber})"
            }

    private fun nextGeneration(current: Long): Long =
        if (current == Long.MAX_VALUE) 1L else current + 1L

    private fun nextSequence(current: Long): Long =
        if (current == Long.MAX_VALUE) 1L else current + 1L

    companion object {
        const val INTERVAL_MS = 2000L
        const val STALL_MS = 5000L
        const val STALL_PERSIST_INTERVAL_MS = 5000L

        private const val STALL_COUNT = "android_main_watchdog_stall_count"
        private const val LAST_STALL_AT = "android_main_watchdog_last_stall_at"
        private const val LAST_STALL_LAG_MS = "android_main_watchdog_last_stall_lag_ms"
        private const val LAST_STALL_STACK = "android_main_watchdog_last_stall_stack"
        private const val MAX_LAG_MS = "android_main_watchdog_max_lag_ms"
        private const val STACK_FRAME_LIMIT = 12
    }
}

package app.netpilot.android

import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLongArray

/**
 * Cumulative time in host operations that can delay a TUN DNS request.
 * These are process-level totals, never a per-query stopwatch. A failed
 * operation still consumed time. Only fixed labels and numbers can escape.
 */
internal class AndroidDnsHandoffTimings(private val nowNanos: () -> Long = System::nanoTime) {
    enum class Stage(val key: String) {
        Bootstrap("dnsHostBootstrapMicros"),
        Establish("dnsHostEstablishMicros"),
        Commit("dnsHostCommitMicros"),
        Attach("dnsHostAttachMicros"),
        Load("dnsHostLoadMicros"),
        Select("dnsHostSelectMicros"),
        Listen("dnsHostListenMicros"),
        Switch("dnsHostSwitchMicros"),
    }

    private val totals = AtomicLongArray(Stage.entries.size)

    fun <T> measure(stage: Stage, operation: () -> T): T {
        val before = nowNanos()
        return try {
            operation()
        } finally {
            record(stage, before)
        }
    }

    // Captured on the exact pause returned by the native listener. A late
    // completion cannot consume or extend a newer transition's interval.
    fun trackSwitch(finish: (Boolean) -> Unit): (Boolean) -> Unit {
        val before = nowNanos()
        val completed = AtomicBoolean()
        return { ready ->
            if (completed.compareAndSet(false, true)) {
                record(Stage.Switch, before)
                finish(ready)
            }
        }
    }

    private fun record(stage: Stage, before: Long) {
        totals.addAndGet(stage.ordinal, (nowNanos() - before).coerceAtLeast(0L) / 1_000L)
    }

    fun snapshot(): Map<String, Long> = Stage.entries.associate { it.key to totals.get(it.ordinal) }

    companion object {
        val process = AndroidDnsHandoffTimings()
    }
}

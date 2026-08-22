package app.netpilot.android

/** One cancellable deadline per monitor; retries reuse it with bounded backoff. */
internal class AndroidRoutePlanSnapshotExpiry(
    private val deadlines: AndroidRuntimeMonitorTelemetryDeadlinePort,
    private val nowMs: () -> Long,
    private val onWake: (Wake) -> Unit,
    private val onUnavailable: () -> Unit,
) {
    internal class Wake(val expectation: AndroidRoutePlanSnapshotExpectation) {
        internal var retryCount = 0
    }

    private val lock = Any()
    private var current: Wake? = null
    private var handle: AndroidBoundedDeadlineHandle? = null
    private var pending: Any? = null
    private var closed = false

    fun arm(expectation: AndroidRoutePlanSnapshotExpectation, validUntilUnixMS: Long) {
        val wake = Wake(expectation)
        synchronized(lock) {
            if (closed) return
            handle?.cancelAndAwait(0L)
            handle = null
            pending = null
            current = wake
        }
        schedule(wake, (validUntilUnixMS - nowMs()).coerceAtLeast(1L))
    }

    fun isCurrent(wake: Wake): Boolean = synchronized(lock) { !closed && current === wake }

    /** A successful replacement installs a new token, making this a no-op. */
    fun retry(wake: Wake) {
        val delay = synchronized(lock) {
            if (closed || current !== wake || pending != null) return
            val delay = (1_000L shl wake.retryCount).coerceAtMost(30_000L)
            wake.retryCount = (wake.retryCount + 1).coerceAtMost(5)
            delay
        }
        schedule(wake, delay)
    }

    fun cancel() {
        synchronized(lock) {
            current = null
            handle?.cancelAndAwait(0L)
            handle = null
            pending = null
        }
    }

    fun close() {
        synchronized(lock) { closed = true }
        cancel()
    }

    private fun schedule(wake: Wake, delayMs: Long) {
        val unavailable = synchronized(lock) {
            if (closed || current !== wake || pending != null) return
            val ticket = Any()
            pending = ticket
            val scheduled = deadlines.schedule(delayMs) {
                val accepted = synchronized(lock) {
                    if (closed || current !== wake || pending !== ticket) false else {
                        handle = null
                        pending = null
                        true
                    }
                }
                if (accepted) onWake(wake)
            }
            if (closed || current !== wake || pending !== ticket) {
                scheduled?.cancelAndAwait(0L)
            } else {
                handle = scheduled
                if (scheduled == null) pending = null
            }
            scheduled == null
        }
        if (unavailable) synchronized(lock) {
            if (!closed && current === wake && pending == null) onUnavailable()
        }
    }
}

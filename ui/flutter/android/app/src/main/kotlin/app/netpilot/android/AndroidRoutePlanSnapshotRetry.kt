package app.netpilot.android

/** One cancellable retry burst. It stores authority identity, never a Core payload. */
internal class AndroidRoutePlanSnapshotRetry<S : Any>(
    private val deadlines: AndroidRuntimeMonitorTelemetryDeadlinePort,
    private val onWake: (S) -> Unit,
    private val onExhausted: () -> Unit,
    private val sameBurst: (S, S) -> Boolean,
) {
    // Preserve positional and trailing-lambda callers of the original API.
    constructor(
        deadlines: AndroidRuntimeMonitorTelemetryDeadlinePort,
        onWake: (S) -> Unit,
        onExhausted: () -> Unit,
    ) : this(deadlines, onWake, onExhausted, { left, right -> left == right })

    private class Burst<S>(var source: S) {
        var attempts = 0
        var exhausted = false
    }

    private val lock = Any()
    private var burst: Burst<S>? = null
    private var pending: Any? = null
    private var handle: AndroidBoundedDeadlineHandle? = null
    private var closed = false

    /** Only a live timer for this exact source can take responsibility for a newer read. */
    fun hasPending(source: S): Boolean = synchronized(lock) {
        !closed && pending != null && burst?.source == source
    }

    fun request(source: S, isCurrent: () -> Boolean = { true }) {
        synchronized(lock) {
            // Validate after obtaining the retry lock, before replacing/cancelling
            // its burst. An old caller paused before this lock cannot erase a
            // newer configuration's recovery timer.
            if (closed || !isCurrent()) return
            val previous = burst
            if (previous == null || !sameBurst(previous.source, source)) {
                handle?.cancelAndAwait(0L)
                handle = null
                pending = null
                burst = Burst(source)
            } else if (previous.source != source) {
                // A revoked publication gets a fresh token, not a fresh budget.
                // Preserve attempts for the same owner/configuration/network and
                // ensure an already-scheduled old token cannot execute it.
                handle?.cancelAndAwait(0L)
                handle = null
                pending = null
                previous.source = source
            }
            val current = checkNotNull(burst)
            if (pending != null || current.exhausted) return
            if (current.attempts == MAX_ATTEMPTS) {
                current.exhausted = true
                onExhausted()
                return
            }
            val ticket = Any()
            pending = ticket
            val delay = 250L shl current.attempts++
            val scheduled = deadlines.schedule(delay) {
                val acceptedSource = synchronized(lock) {
                    if (closed || burst !== current || pending !== ticket) null else {
                        handle = null
                        pending = null
                        current.source
                    }
                }
                if (acceptedSource != null) onWake(acceptedSource)
            }
            if (closed || burst !== current || pending !== ticket) {
                scheduled?.cancelAndAwait(0L)
            } else {
                handle = scheduled
                if (scheduled == null) {
                    pending = null
                    current.exhausted = true
                    onExhausted()
                }
            }
        }
    }

    fun cancel() = synchronized(lock) {
        burst = null
        pending = null
        handle?.cancelAndAwait(0L)
        handle = null
    }

    fun close() = synchronized(lock) {
        closed = true
        cancel()
    }

    companion object {
        // Six backoff delays total 15.75 seconds, excluding bounded task time. A
        // new configuration/network gets a
        // new burst; evidence-only StateVersion movement does not reset it.
        const val MAX_ATTEMPTS = 6
    }
}

package app.netpilot.android

/** Result of submitting a post-commit outbox wake hint. */
internal enum class AndroidPlatformOutboxWakeDisposition {
    Scheduled,
    DuplicatePending,
}

/**
 * Wake-only worker boundary.
 *
 * The ticket is not an effect claim and must never be executed directly. An implementation must
 * re-read the durable authority, locate the exact Ready effect, and acquire its durable claim
 * before releasing any external work. [wakeDrained] is called after that read/claim wake has been
 * consumed, not after the external effect finishes.
 */
internal fun interface AndroidPlatformOutboxClaimWorker {
    fun wakeForDurableClaim(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        wakeDrained: () -> Unit,
    )
}

/**
 * Delivers post-commit work as idempotent wake hints without executing an outbox effect.
 *
 * Exact duplicate tickets are coalesced while their worker wake remains pending. A worker-delivery
 * failure removes the pending marker so the same committed ticket remains retryable. Tokens fence
 * late or duplicated completion callbacks from clearing a newer wake for the same ticket.
 */
internal class AndroidPlatformOutboxScheduler(
    private val worker: AndroidPlatformOutboxClaimWorker,
) {
    private val lock = Any()
    private val pending = mutableMapOf<AndroidPlatformStatePostCommitWorkTicket, Any>()

    fun schedule(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
    ): AndroidPlatformOutboxWakeDisposition {
        val token = synchronized(lock) {
            if (pending.containsKey(ticket)) {
                return AndroidPlatformOutboxWakeDisposition.DuplicatePending
            }
            Any().also { pending[ticket] = it }
        }
        val drained = { clearIfCurrent(ticket, token) }
        try {
            worker.wakeForDurableClaim(ticket, drained)
        } catch (failure: Throwable) {
            clearIfCurrent(ticket, token)
            throw failure
        }
        return AndroidPlatformOutboxWakeDisposition.Scheduled
    }

    internal fun pendingWakeCountForTests(): Int = synchronized(lock) { pending.size }

    private fun clearIfCurrent(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        token: Any,
    ) {
        synchronized(lock) {
            if (pending[ticket] === token) pending.remove(ticket)
        }
    }
}

package app.netpilot.android

import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.TimeUnit

/** Timer-only boundary. The callback still has no authority to execute a durable effect. */
internal fun interface AndroidPlatformDelayedOutboxTimer {
    fun schedule(delayMs: Long, callback: () -> Unit)
}

/** Production Java/Android timer adapter; ownership and shutdown remain with the process root. */
internal class AndroidPlatformScheduledExecutorOutboxTimer(
    private val executor: ScheduledExecutorService,
) : AndroidPlatformDelayedOutboxTimer {
    override fun schedule(delayMs: Long, callback: () -> Unit) {
        require(delayMs > 0) { "delayed outbox timer requires a positive delay" }
        executor.schedule(callback, delayMs, TimeUnit.MILLISECONDS)
    }
}

internal fun interface AndroidPlatformDelayedOutboxRetryReporter {
    fun failed(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        rejectedAttempt: Long,
        failure: Throwable,
    )
}

/** Immediate wake-only boundary supplied by the process publication gate. */
internal fun interface AndroidPlatformDelayedOutboxImmediateScheduler {
    fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket)
}

internal class AndroidPlatformDelayedOutboxRetryException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/**
 * Coalesces process-local native retry timers without weakening durable outbox authority.
 *
 * A timer carries only a wake hint. When it fires, the normal process scheduler re-reads and
 * claims the exact Ready row before any handler can run. The durable row therefore survives timer
 * rejection, process death, and immediate-scheduler failure; process-start scanning can recover it.
 */
internal class AndroidPlatformDelayedOutboxRetryScheduler(
    private val timer: AndroidPlatformDelayedOutboxTimer,
    private val immediateScheduler: AndroidPlatformDelayedOutboxImmediateScheduler,
    private val clock: () -> Long,
    private val reporter: AndroidPlatformDelayedOutboxRetryReporter =
        AndroidPlatformDelayedOutboxRetryReporter { _, _, _ -> },
) : AndroidPlatformNativeRetryScheduler, AndroidPlatformNotificationRetryScheduler {
    private val lock = Any()
    private val pending = mutableMapOf<RetryKey, PendingRetry>()

    override fun schedule(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        notBeforeUnixMs: Long,
        rejectedAttempt: Long,
    ) {
        val nowUnixMs = positiveClock()
        requireRetry(ticket, notBeforeUnixMs, rejectedAttempt, nowUnixMs)
        val key = RetryKey(ticket.effectID, rejectedAttempt)
        val token = Any()
        val retry = PendingRetry(ticket, notBeforeUnixMs, token)
        synchronized(lock) {
            pending[key]?.let { existing ->
                if (existing.ticket == ticket && existing.notBeforeUnixMs == notBeforeUnixMs) {
                    return
                }
                fail("outbox retry key is already bound to another wake")
            }
            pending[key] = retry
        }
        // Repository re-reads or a briefly descheduled caller may consume the whole backoff.
        // Once the deadline elapsed, a one-millisecond timer remains asynchronous while still
        // respecting the not-before contract.
        val delayMs = maxOf(1L, notBeforeUnixMs - nowUnixMs)
        try {
            timer.schedule(delayMs) { fire(key, retry) }
        } catch (failure: Throwable) {
            synchronized(lock) {
                if (pending[key]?.token === token) pending.remove(key)
            }
            throw AndroidPlatformDelayedOutboxRetryException(
                "outbox retry timer rejected the durable wake hint",
                failure,
            )
        }
    }

    internal fun pendingRetryCountForTests(): Int = synchronized(lock) { pending.size }

    private fun fire(key: RetryKey, retry: PendingRetry) {
        val current = synchronized(lock) {
            pending[key]
                ?.takeIf { it.token === retry.token }
                ?.also { pending.remove(key) }
        } ?: return
        try {
            immediateScheduler.schedule(current.ticket)
        } catch (failure: Throwable) {
            try {
                reporter.failed(current.ticket, key.rejectedAttempt, failure)
            } catch (reportFailure: Throwable) {
                if (reportFailure !== failure) failure.addSuppressed(reportFailure)
            }
        }
    }

    private fun requireRetry(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        notBeforeUnixMs: Long,
        rejectedAttempt: Long,
        nowUnixMs: Long,
    ) {
        if (
            ticket.kind !in RETRYABLE_EFFECTS ||
            rejectedAttempt <= 0 ||
            notBeforeUnixMs <= 0 ||
            (notBeforeUnixMs > nowUnixMs &&
                notBeforeUnixMs - nowUnixMs > MAX_RETRY_DELAY_MS)
        ) {
            fail("outbox retry wake is outside its bounded delayed contract")
        }
    }

    private fun positiveClock(): Long {
        val value = try {
            clock()
        } catch (failure: Throwable) {
            throw AndroidPlatformDelayedOutboxRetryException(
                "outbox retry clock failed",
                failure,
            )
        }
        if (value <= 0) fail("outbox retry clock is not positive")
        return value
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformDelayedOutboxRetryException(message)

    private data class RetryKey(
        val effectID: String,
        val rejectedAttempt: Long,
    )

    private data class PendingRetry(
        val ticket: AndroidPlatformStatePostCommitWorkTicket,
        val notBeforeUnixMs: Long,
        val token: Any,
    )

    private companion object {
        const val MAX_RETRY_DELAY_MS = 5 * 60_000L
        val RETRYABLE_EFFECTS = setOf(
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            AndroidHostCommandEffectKind.PublishNotification,
        )
    }
}

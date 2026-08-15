package app.netpilot.android

import android.os.Handler
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Bounded-worker retry scheduling for physical-underlay transactions.
 *
 * Production reuses an existing Android [Handler]; this adapter never creates a thread, timer, or
 * unbounded executor. Each ticket owns one Runnable and an exact cancellation fence.
 */
internal class AndroidUnderlayHandlerRetryScheduler(
    private val postDelayed: (Runnable, Long) -> Boolean,
    private val removeCallbacks: (Runnable) -> Unit,
) : AndroidUnderlayRetryScheduler {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidUnderlayRetryCancellation {
        require(delayMs >= 0L) { "underlay retry delay must not be negative" }
        val settled = AtomicBoolean()
        val runnable = Runnable {
            if (settled.compareAndSet(false, true)) {
                action()
            }
        }
        check(postDelayed(runnable, delayMs)) {
            settled.set(true)
            "underlay retry handler rejected its ticket"
        }
        return AndroidUnderlayRetryCancellation {
            if (settled.compareAndSet(false, true)) {
                removeCallbacks(runnable)
            }
        }
    }

    companion object {
        fun forHandler(handler: Handler): AndroidUnderlayHandlerRetryScheduler =
            AndroidUnderlayHandlerRetryScheduler(
                postDelayed = handler::postDelayed,
                removeCallbacks = handler::removeCallbacks,
            )
    }
}

package app.netpilot.android

import android.os.Handler
import android.os.Looper
import java.util.concurrent.ExecutionException
import java.util.concurrent.FutureTask
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException

/** Executes one narrow framework invocation on its required platform thread. */
internal fun interface AndroidPlatformOutboxThreadHandoff {
    fun executeAndWait(action: () -> Unit)
}

internal class AndroidPlatformOutboxThreadHandoffException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/**
 * Moves only `VpnService.prepare` plus `startActivityForResult` to Android's main thread.
 *
 * Durable claim validation, Broker reads, callback capture, and settlement deliberately stay on
 * the process outbox executor. [launchEligible] is evaluated inside the handed-off action, so an
 * Activity pause/destroy fence that wins while the background worker is waiting prevents a late
 * framework launch.
 */
internal class AndroidPlatformThreadHandoffVpnPermissionLauncher(
    private val delegate: AndroidActivityVpnPermissionLauncher,
    private val handoff: AndroidPlatformOutboxThreadHandoff,
    private val launchEligible: () -> Boolean = { true },
) : AndroidActivityVpnPermissionLauncher {
    override fun launch(
        request: AndroidActivityVpnPermissionLaunchRequest,
    ): AndroidActivityVpnPermissionLaunchOutcome {
        var outcome: AndroidActivityVpnPermissionLaunchOutcome? = null
        handoff.executeAndWait {
            if (!launchEligible()) {
                throw AndroidPlatformActivityVpnPermissionHandlerException(
                    "VPN permission Activity lifecycle no longer permits a framework launch",
                )
            }
            outcome = delegate.launch(request)
        }
        return outcome ?: throw AndroidPlatformOutboxThreadHandoffException(
            "Android main-thread VPN permission launcher returned no outcome",
        )
    }
}

/** Android main-thread implementation used only by the narrow Activity framework call. */
internal class AndroidMainThreadOutboxHandoff(
    private val handler: Handler = Handler(Looper.getMainLooper()),
    private val timeoutMs: Long = DEFAULT_TIMEOUT_MS,
) : AndroidPlatformOutboxThreadHandoff {
    init {
        require(timeoutMs in 1..MAX_TIMEOUT_MS) { "outbox main-thread timeout is invalid" }
    }

    override fun executeAndWait(action: () -> Unit) {
        if (Looper.myLooper() == handler.looper) {
            action()
            return
        }
        val task = FutureTask<Unit> { action() }
        if (!handler.post(task)) {
            throw AndroidPlatformOutboxThreadHandoffException(
                "Android main thread rejected the outbox handler",
            )
        }
        try {
            task.get(timeoutMs, TimeUnit.MILLISECONDS)
        } catch (failure: InterruptedException) {
            Thread.currentThread().interrupt()
            throw AndroidPlatformOutboxThreadHandoffException(
                "interrupted while waiting for the Android main-thread outbox handler",
                failure,
            )
        } catch (failure: TimeoutException) {
            // Do not cancel: the runnable may already have crossed the framework boundary. The
            // durable claim remains fenced and reconciliation owns the uncertain outcome.
            throw AndroidPlatformOutboxThreadHandoffException(
                "Android main-thread outbox handler did not finish within its bounded wait",
                failure,
            )
        } catch (failure: ExecutionException) {
            val cause = failure.cause ?: failure
            if (cause is RuntimeException) throw cause
            if (cause is Error) throw cause
            throw AndroidPlatformOutboxThreadHandoffException(
                "Android main-thread outbox handler failed",
                cause,
            )
        }
    }

    private companion object {
        const val DEFAULT_TIMEOUT_MS = 5_000L
        const val MAX_TIMEOUT_MS = 30_000L
    }
}

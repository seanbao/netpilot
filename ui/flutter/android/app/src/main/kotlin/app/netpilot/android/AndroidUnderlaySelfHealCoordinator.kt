package app.netpilot.android

import java.net.SocketTimeoutException
import java.util.concurrent.ScheduledThreadPoolExecutor
import java.util.concurrent.TimeUnit

/** One instance per Service/TUN generation. Route publication stays in the underlay transaction. */
internal class AndroidUnderlaySelfHealCoordinator(
    private val scheduler: AndroidUnderlayRetryScheduler,
    private val nowMs: () -> Long,
    private val captureConnectionClose: () -> (() -> Int)?,
    private val isSessionLive: () -> Boolean,
    private val recordEvent: (String) -> Unit,
    val powerWake: AndroidPowerWakeSelfHealCoordinator? = null,
    private val pauseNewStarts: () -> ((Boolean) -> Unit)? = { null },
) {
    private data class Underlay(
        val handle: Long,
        val transport: AndroidRoutingNetworkTransport,
        val interfaceName: String,
        val routingAddresses: Set<String>,
    )

    private class Recovery(
        val from: AndroidRoutingNetworkTransport,
        val to: AndroidRoutingNetworkTransport,
        val afterPhysicalLoss: Boolean,
        var settleAtMs: Long,
        var attempts: Int = 0,
        val closeConnections: (() -> Int)?,
    )

    private class Ticket {
        var cancellation: AndroidUnderlayRetryCancellation? = null
    }

    private val lock = Any()
    private var established: Underlay? = null
    private var afterPhysicalLoss = false
    private var suspendedSinceMs: Long? = null
    private var routeReady = false
    private var retired = false
    private var pending: Recovery? = null
    private var scheduled: Ticket? = null
    private var inFlight = false
    private var lastStartedMs: Long? = null
    private var waitingStarts: ((Boolean) -> Unit)? = null

    // The service supplies SystemClock.elapsedRealtime, which advances during suspend.
    fun elapsedRealtimeMs(): Long = nowMs()

    fun canReobserve(): Boolean = synchronized(lock) { !retired && isSessionLive() }

    fun reportRouteEvent(event: String) {
        runCatching { if (canReobserve()) recordEvent(event) }
    }

    // Called by the serialized binding transaction, never by a raw
    // onAvailable callback. A rollback can also restore a committed route.
    fun onBindingChanged(ready: Boolean) = synchronized(lock) {
        if (retired || established == null) return@synchronized
        if (ready) {
            finishWaitingStarts(true)
        } else if (waitingStarts == null && isSessionLive()) {
            waitingStarts = runCatching(pauseNewStarts).getOrNull()
        }
    }

    private fun finishWaitingStarts(ready: Boolean) {
        val finish = waitingStarts ?: return
        waitingStarts = null
        runCatching { finish(ready) }
    }

    fun onRouteInvalidated(networkHandle: Long, reason: AndroidPhysicalNetworkInvalidationReason): Unit = synchronized(lock) {
        // A candidate can disappear before any socket ever used it.
        if (retired || established?.handle != networkHandle) return
        routeReady = false
        cancelScheduledLocked()
        if (reason == AndroidPhysicalNetworkInvalidationReason.BLOCKED ||
            reason == AndroidPhysicalNetworkInvalidationReason.SUSPENDED
        ) {
            if (suspendedSinceMs == null) suspendedSinceMs = nowMs()
            return
        }
        finishSuspension()
        when (reason) {
            AndroidPhysicalNetworkInvalidationReason.LOST,
            AndroidPhysicalNetworkInvalidationReason.CALLBACK_UNAVAILABLE,
            AndroidPhysicalNetworkInvalidationReason.LINK_ADDRESSES_MISSING,
            -> afterPhysicalLoss = true
            else -> Unit
        }
    }

    private fun finishSuspension() {
        suspendedSinceMs?.let { if (nowMs() - it >= MIN_SUSPENSION_MS) afterPhysicalLoss = true }
        suspendedSinceMs = null
    }

    /** Called after route and DNS effects succeed, while new outbound socket binds are gated. */
    fun beforeRouteCommit(
        handle: Long,
        transport: AndroidRoutingNetworkTransport,
        interfaceName: String = "",
        routingAddresses: Set<String> = emptySet(),
    ): Unit = synchronized(lock) {
        if (retired) return
        finishSuspension()
        val previous = established
        val recovered = afterPhysicalLoss
        established = Underlay(handle, transport, interfaceName, routingAddresses)
        afterPhysicalLoss = false
        if (previous == null) return
        if (!recovered && previous.handle == handle && previous.transport == transport &&
            previous.interfaceName == interfaceName && routingAddresses.containsAll(previous.routingAddresses)
        ) return
        if (!isSessionLive()) return

        routeReady = false
        cancelScheduledLocked()
        pending = Recovery(
            from = pending?.from ?: previous.transport,
            to = transport,
            afterPhysicalLoss = recovered || pending?.afterPhysicalLoss == true,
            settleAtMs = nowMs() + SETTLE_MS,
            closeConnections = runCatching(captureConnectionClose).getOrNull(),
        )
    }

    fun onRouteCommitted(): Unit = synchronized(lock) {
        if (retired) return
        routeReady = true
        scheduleLocked()
    }

    fun retire() = synchronized(lock) {
        powerWake?.retire()
        retired = true
        finishWaitingStarts(false)
        pending = null
        cancelScheduledLocked()
    }

    private fun scheduleLocked() {
        val work = pending ?: return
        if (!routeReady || inFlight || scheduled != null) return
        val allowedAt = lastStartedMs?.plus(RETRY_BASE_MS) ?: work.settleAtMs
        val delay = (maxOf(work.settleAtMs, allowedAt) - nowMs()).coerceAtLeast(0L)
        val ticket = Ticket()
        scheduled = ticket
        try {
            ticket.cancellation = scheduler.schedule(delay) { runScheduled(ticket) }
        } catch (_: Exception) {
            scheduled = null
            pending = null
        }
    }

    private fun cancelScheduledLocked() {
        val ticket = scheduled
        scheduled = null
        ticket?.cancellation?.cancel()
    }

    private fun runScheduled(ticket: Ticket) {
        val (work, startedAt) = synchronized(lock) {
            if (retired || scheduled !== ticket) return
            scheduled = null
            val work = pending ?: return
            if (!isSessionLive()) {
                pending = null
                return
            }
            work.attempts++
            inFlight = true
            work to nowMs().also { lastStartedMs = it }
        }

        val result = work.closeConnections?.let { runCatching(it) }
        synchronized(lock) {
            inFlight = false
            if (retired || !isSessionLive()) return
            val kind = if (work.afterPhysicalLoss) "recovered" else "switched"
            val transport = "${work.from.name.lowercase()}->${work.to.name.lowercase()}"
            val elapsedMs = (nowMs() - startedAt).coerceAtLeast(0L)
            val incomplete = result?.getOrNull() == -1 || result?.exceptionOrNull() is SocketTimeoutException
            val retry = pending === work && incomplete && work.attempts < MAX_ATTEMPTS
            if (retry) {
                work.settleAtMs = nowMs() + (RETRY_BASE_MS shl (work.attempts - 1))
            } else if (pending === work) {
                pending = null
            }
            val outcome = when {
                result == null -> "unavailable"
                retry -> "pending attempt=${work.attempts}"
                incomplete -> "retry_exhausted"
                result.isSuccess -> "ok closed=${result.getOrThrow()}"
                else -> "failed"
            }
            recordEvent("underlay_self_heal_triggered kind=$kind transport=$transport elapsed_ms=$elapsedMs result=$outcome")
            scheduleLocked()
        }
    }

    companion object {
        private const val MIN_SUSPENSION_MS = 3_000L
        const val MAX_ATTEMPTS = 4
        private const val SETTLE_MS = 300L
        const val RETRY_BASE_MS = 1_500L
    }
}

/** The executor waits idle between one-shot recovery requests. */
internal object AndroidUnderlaySelfHealWorker : AndroidUnderlayRetryScheduler {
    private val executor = ScheduledThreadPoolExecutor(1) { task ->
        Thread(task, "NetPilot-UnderlaySelfHeal").apply { isDaemon = true }
    }.apply { removeOnCancelPolicy = true }

    override fun schedule(delayMs: Long, action: () -> Unit): AndroidUnderlayRetryCancellation {
        val future = executor.schedule(Runnable { action() }, delayMs, TimeUnit.MILLISECONDS)
        return AndroidUnderlayRetryCancellation { future.cancel(false) }
    }
}

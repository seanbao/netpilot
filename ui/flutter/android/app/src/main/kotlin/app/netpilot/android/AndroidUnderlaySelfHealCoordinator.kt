package app.netpilot.android

import java.util.concurrent.ScheduledThreadPoolExecutor
import java.util.concurrent.TimeUnit

/** One instance per Service/TUN generation. Route publication stays in the underlay transaction. */
internal class AndroidUnderlaySelfHealCoordinator(
    private val scheduler: AndroidUnderlayRetryScheduler,
    private val nowMs: () -> Long,
    private val captureConnectionClose: () -> (() -> Int)?,
    private val isSessionLive: () -> Boolean,
    private val recordEvent: (String) -> Unit,
) {
    private data class Underlay(val handle: Long, val transport: AndroidRoutingNetworkTransport)

    private class Recovery(
        val from: AndroidRoutingNetworkTransport,
        val to: AndroidRoutingNetworkTransport,
        val afterPhysicalLoss: Boolean,
        val settleAtMs: Long,
        val closeConnections: (() -> Int)?,
    )

    private class Ticket {
        var cancellation: AndroidUnderlayRetryCancellation? = null
    }

    private val lock = Any()
    private var established: Underlay? = null
    private var afterPhysicalLoss = false
    private var routeReady = false
    private var retired = false
    private var pending: Recovery? = null
    private var scheduled: Ticket? = null
    private var inFlight = false
    private var lastStartedMs: Long? = null

    fun onRouteInvalidated(reason: AndroidPhysicalNetworkInvalidationReason): Unit = synchronized(lock) {
        if (retired) return
        routeReady = false
        cancelScheduledLocked()
        if (established == null) return
        when (reason) {
            AndroidPhysicalNetworkInvalidationReason.LOST,
            AndroidPhysicalNetworkInvalidationReason.CALLBACK_UNAVAILABLE,
            AndroidPhysicalNetworkInvalidationReason.LINK_ADDRESSES_MISSING,
            -> afterPhysicalLoss = true
            else -> Unit
        }
    }

    /** Called after route and DNS effects succeed, while new outbound socket binds are gated. */
    fun beforeRouteCommit(handle: Long, transport: AndroidRoutingNetworkTransport): Unit = synchronized(lock) {
        if (retired) return
        val previous = established
        val recovered = afterPhysicalLoss
        established = Underlay(handle, transport)
        afterPhysicalLoss = false
        if (previous == null || (previous.handle == handle && !recovered)) return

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
        retired = true
        pending = null
        cancelScheduledLocked()
    }

    private fun scheduleLocked() {
        val work = pending ?: return
        if (!routeReady || inFlight || scheduled != null) return
        val allowedAt = lastStartedMs?.plus(COOLDOWN_MS) ?: work.settleAtMs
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
            pending = null
            if (!isSessionLive()) return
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
            val outcome = when {
                result == null -> "unavailable"
                result.isSuccess -> "ok closed=${result.getOrThrow()}"
                else -> "failed"
            }
            recordEvent("underlay_self_heal_triggered kind=$kind transport=$transport elapsed_ms=$elapsedMs result=$outcome")
            scheduleLocked()
        }
    }

    private companion object {
        const val SETTLE_MS = 300L
        const val COOLDOWN_MS = 1_500L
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

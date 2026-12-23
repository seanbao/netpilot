package app.netpilot.android

import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.TimeUnit
import java.util.concurrent.ScheduledFuture

internal interface AndroidWatchdogTaskScheduler {
    fun schedule(delayMs: Long, action: () -> Unit)
    fun scheduleWithFixedDelay(initialDelayMs: Long, delayMs: Long, action: () -> Unit)
    fun cancelPeriodic()
    fun shutdownNow()
}

internal class ExecutorAndroidWatchdogTaskScheduler(
    private val executor: ScheduledExecutorService,
) : AndroidWatchdogTaskScheduler {
    private val periodic = mutableListOf<ScheduledFuture<*>>()

    override fun schedule(delayMs: Long, action: () -> Unit) {
        executor.schedule({ action() }, delayMs, TimeUnit.MILLISECONDS)
    }

    override fun scheduleWithFixedDelay(initialDelayMs: Long, delayMs: Long, action: () -> Unit) {
        periodic += executor.scheduleWithFixedDelay({ action() }, initialDelayMs, delayMs, TimeUnit.MILLISECONDS)
    }

    override fun cancelPeriodic() {
        periodic.forEach { it.cancel(false) }
        periodic.clear()
    }

    override fun shutdownNow() {
        periodic.clear()
        executor.shutdownNow()
    }
}

internal class AndroidWatchdogCoordinator(
    private val mainThreadWatchdog: AndroidMainThreadWatchdog,
    private val flutterHeartbeatDiagnostics: FlutterHeartbeatDiagnostics,
    private val scheduler: AndroidWatchdogTaskScheduler,
) {
    private val lifecycleLock = Any()
    private var started = false
    private var closed = false
    private var visible = true
    private var requested = false
    private var generation = 0L

    fun setVisible(value: Boolean) = synchronized(lifecycleLock) {
        if (closed || value == visible) return@synchronized
        visible = value
        if (!visible && started) {
            started = false
            mainThreadWatchdog.stop()
            scheduler.cancelPeriodic()
        } else if (visible && requested) {
            start()
        }
    }

    fun start() = synchronized(lifecycleLock) {
        requested = true
        if (!visible || started || closed || !mainThreadWatchdog.start()) {
            return@synchronized
        }
        started = true
        val epoch = ++generation
        try {
            scheduler.scheduleWithFixedDelay(
                initialDelayMs = 0L,
                delayMs = AndroidMainThreadWatchdog.INTERVAL_MS,
            ) {
                sampleMainThreadWatchdog(epoch)
            }
            scheduler.scheduleWithFixedDelay(
                initialDelayMs = FlutterHeartbeatDiagnostics.WATCHDOG_INTERVAL_MS,
                delayMs = FlutterHeartbeatDiagnostics.WATCHDOG_INTERVAL_MS,
            ) {
                sampleFlutterHeartbeatWatchdog(epoch)
            }
        } catch (failure: Throwable) {
            started = false
            closed = true
            mainThreadWatchdog.stop()
            scheduler.shutdownNow()
            throw failure
        }
    }

    fun stop() = synchronized(lifecycleLock) {
        if (closed) {
            return@synchronized
        }
        closed = true
        started = false
        mainThreadWatchdog.stop()
        scheduler.shutdownNow()
    }

    private fun sampleMainThreadWatchdog(epoch: Long) = synchronized(lifecycleLock) {
        if (!started || generation != epoch) return@synchronized
        val sample = mainThreadWatchdog.sample() ?: return@synchronized
        scheduler.schedule(AndroidMainThreadWatchdog.STALL_MS) {
            // stop() invalidates any delayed check from a previous foreground.
            mainThreadWatchdog.persistStallIfUnacked(sample)
        }
    }

    private fun sampleFlutterHeartbeatWatchdog(epoch: Long) = synchronized(lifecycleLock) {
        if (!started || generation != epoch) {
            return@synchronized
        }
        flutterHeartbeatDiagnostics.recordWatchdogStallIfStale(
            mainThreadWatchdog.sessionStartedAt(),
        )
    }
}

package app.netpilot.android

import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.TimeUnit

internal interface AndroidWatchdogTaskScheduler {
    fun schedule(delayMs: Long, action: () -> Unit)
    fun scheduleWithFixedDelay(initialDelayMs: Long, delayMs: Long, action: () -> Unit)
    fun shutdownNow()
}

internal class ExecutorAndroidWatchdogTaskScheduler(
    private val executor: ScheduledExecutorService,
) : AndroidWatchdogTaskScheduler {
    override fun schedule(delayMs: Long, action: () -> Unit) {
        executor.schedule({ action() }, delayMs, TimeUnit.MILLISECONDS)
    }

    override fun scheduleWithFixedDelay(initialDelayMs: Long, delayMs: Long, action: () -> Unit) {
        executor.scheduleWithFixedDelay({ action() }, initialDelayMs, delayMs, TimeUnit.MILLISECONDS)
    }

    override fun shutdownNow() {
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

    fun start() = synchronized(lifecycleLock) {
        if (started || closed || !mainThreadWatchdog.start()) {
            return@synchronized
        }
        started = true
        try {
            scheduler.scheduleWithFixedDelay(
                initialDelayMs = 0L,
                delayMs = AndroidMainThreadWatchdog.INTERVAL_MS,
            ) {
                sampleMainThreadWatchdog()
            }
            scheduler.scheduleWithFixedDelay(
                initialDelayMs = FlutterHeartbeatDiagnostics.WATCHDOG_INTERVAL_MS,
                delayMs = FlutterHeartbeatDiagnostics.WATCHDOG_INTERVAL_MS,
            ) {
                sampleFlutterHeartbeatWatchdog()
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

    private fun sampleMainThreadWatchdog() {
        if (!isStarted()) {
            return
        }
        val sample = mainThreadWatchdog.sample() ?: return
        synchronized(lifecycleLock) {
            if (!started) {
                return@synchronized
            }
            scheduler.schedule(AndroidMainThreadWatchdog.STALL_MS) {
                mainThreadWatchdog.persistStallIfUnacked(sample)
            }
        }
    }

    private fun sampleFlutterHeartbeatWatchdog() = synchronized(lifecycleLock) {
        if (!started) {
            return@synchronized
        }
        flutterHeartbeatDiagnostics.recordWatchdogStallIfStale(
            mainThreadWatchdog.sessionStartedAt(),
        )
    }

    private fun isStarted(): Boolean = synchronized(lifecycleLock) { started }
}

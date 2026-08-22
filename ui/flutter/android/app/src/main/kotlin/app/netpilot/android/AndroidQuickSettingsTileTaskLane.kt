package app.netpilot.android

import java.util.concurrent.Executor
import java.util.concurrent.atomic.AtomicBoolean

/**
 * State refreshes retain only the latest waiting read and cannot queue ahead of a user toggle.
 * Lifecycle commands remain single flight; each admitted action still reads durable authority.
 */
internal class AndroidQuickSettingsTileTaskLane(
    private val toggleExecutor: Executor,
    private val readExecutor: Executor,
) {
    private val toggleInFlight = AtomicBoolean(false)
    private val readLock = Any()
    private var readInFlight = false
    private var pendingRead: ReadRequest? = null

    fun submitToggle(
        action: () -> AndroidQuickSettingsTileToggleResult,
        completion: (Result<AndroidQuickSettingsTileToggleResult>) -> Unit,
    ): Boolean {
        if (!toggleInFlight.compareAndSet(false, true)) return false
        try {
            toggleExecutor.execute {
                val result = runCatching(action)
                toggleInFlight.set(false)
                runCatching { completion(result) }
            }
        } catch (failure: Throwable) {
            toggleInFlight.set(false)
            runCatching { completion(Result.failure(failure)) }
        }
        return true
    }

    fun submitRead(
        action: () -> AndroidQuickSettingsTileActionSnapshot,
        completion: (Result<AndroidQuickSettingsTileActionSnapshot>) -> Unit,
    ) {
        val request = ReadRequest(action, completion)
        val launch = synchronized(readLock) {
            if (readInFlight) {
                // Intermediate reads have no mutations or receipts to preserve. Drop their
                // callbacks as well, so a replaced TileService can be collected.
                pendingRead = request
                false
            } else {
                readInFlight = true
                true
            }
        }
        if (!launch) return
        try {
            readExecutor.execute { drainReads(request) }
        } catch (failure: Throwable) {
            val waiting = synchronized(readLock) {
                readInFlight = false
                pendingRead.also { pendingRead = null }
            }
            request.complete(Result.failure(failure))
            waiting?.complete(Result.failure(failure))
        }
    }

    private fun drainReads(first: ReadRequest) {
        var request = first
        while (true) {
            request.complete(runCatching(request.action))
            request = synchronized(readLock) {
                val next = pendingRead
                pendingRead = null
                if (next == null) readInFlight = false
                next
            } ?: return
        }
    }

    private class ReadRequest(
        val action: () -> AndroidQuickSettingsTileActionSnapshot,
        private val completion: (Result<AndroidQuickSettingsTileActionSnapshot>) -> Unit,
    ) {
        fun complete(result: Result<AndroidQuickSettingsTileActionSnapshot>) {
            // A detached UI callback must not strand the process-owned read lane.
            runCatching { completion(result) }
        }
    }
}

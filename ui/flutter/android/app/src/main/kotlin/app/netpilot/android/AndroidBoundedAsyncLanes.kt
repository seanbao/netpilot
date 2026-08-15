package app.netpilot.android

import java.util.PriorityQueue
import java.util.concurrent.ArrayBlockingQueue
import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.locks.ReentrantLock
import kotlin.concurrent.withLock

/** Task contract required by a bounded, replaceable single-thread execution lane. */
internal interface AndroidBoundedAsyncTask : Runnable {
    fun bindExecutionLane(lane: ThreadPoolExecutor)

    fun executionLane(): ThreadPoolExecutor?

    fun isPendingBeforeRun(): Boolean

    fun isRunning(): Boolean

    fun cancelBeforeRun()

    fun interruptIfRunning()
}

/** Exact result of trying to retire the lane occupied by one unresponsive task. */
internal enum class AndroidBoundedAsyncRecoveryResult {
    NotRunning,
    Rotated,
    Exhausted,
}

/**
 * Bounded supervision for asynchronous calls which may ignore interruption.
 *
 * A running deadline retires its single-thread executor and migrates only still-pending tasks to a
 * replacement. The number of live retired executors is hard-capped, so repeated permanent stalls
 * reject later work instead of leaking an unbounded thread per request. Instances may be process
 * owned; callers which share one globally must not shut it down from a narrower lifecycle owner.
 */
internal class AndroidBoundedReplaceableExecutionLane(
    private val threadName: String,
    private val queueCapacity: Int,
    private val maxLiveRetiredLanes: Int = 1,
) {
    private val lock = Any()
    private var current = newExecutionLane()
    private val retired = mutableSetOf<ThreadPoolExecutor>()
    private val shutdownLanes = linkedSetOf<ThreadPoolExecutor>()
    private var exhaustedTask: AndroidBoundedAsyncTask? = null
    private var closed = false

    init {
        require(maxLiveRetiredLanes >= 0) {
            "maximum live retired lane count must not be negative"
        }
    }

    fun execute(task: AndroidBoundedAsyncTask) = synchronized(lock) {
        if (closed) {
            throw RejectedExecutionException("bounded async execution lane is closed")
        }
        reapTerminatedLocked()
        exhaustedTask?.let { exhausted ->
            if (!exhausted.isRunning() || exhausted.executionLane() !== current) {
                exhaustedTask = null
            } else if (retired.size >= maxLiveRetiredLanes) {
                throw RejectedExecutionException("bounded async execution supervision is exhausted")
            } else {
                rotateCurrentLocked()
            }
        }
        task.bindExecutionLane(current)
        current.execute(task)
    }

    fun remove(task: AndroidBoundedAsyncTask): Boolean = synchronized(lock) {
        task.executionLane()?.remove(task) == true
    }

    fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult = synchronized(lock) {
        if (closed) {
            return@synchronized AndroidBoundedAsyncRecoveryResult.Exhausted
        }
        val lane = task.executionLane()
        if (!task.isRunning() || lane == null || lane !== current) {
            return@synchronized AndroidBoundedAsyncRecoveryResult.NotRunning
        }
        reapTerminatedLocked()
        if (retired.size >= maxLiveRetiredLanes) {
            exhaustedTask = task
            AndroidBoundedAsyncRecoveryResult.Exhausted
        } else {
            rotateCurrentLocked()
            AndroidBoundedAsyncRecoveryResult.Rotated
        }
    }

    /**
     * Retires the current lane after an admitted task failed to start before its owner deadline.
     *
     * The task owner must terminalize the exact task before calling this method. Rotation then
     * drops that task (its [AndroidBoundedAsyncTask.isPendingBeforeRun] must be false) while moving
     * only still-live queued tasks. Unlike running recovery, there is no outcome-unknown action;
     * a successful rotation may therefore reopen admission under a new owner generation.
     */
    fun recoverAfterNeverStartedTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult = synchronized(lock) {
        if (closed) {
            return@synchronized AndroidBoundedAsyncRecoveryResult.Exhausted
        }
        val lane = task.executionLane()
        if (lane == null || lane !== current) {
            return@synchronized AndroidBoundedAsyncRecoveryResult.NotRunning
        }
        reapTerminatedLocked()
        if (retired.size >= maxLiveRetiredLanes) {
            AndroidBoundedAsyncRecoveryResult.Exhausted
        } else {
            rotateCurrentLocked()
            AndroidBoundedAsyncRecoveryResult.Rotated
        }
    }

    fun taskFinished(task: AndroidBoundedAsyncTask) {
        synchronized(lock) {
            if (exhaustedTask === task) {
                exhaustedTask = null
            }
            reapTerminatedLocked()
        }
    }

    /** Permanently closes every lane owned by this supervisor and returns its dropped tasks. */
    fun shutdownNow(): List<Runnable> {
        val lanes = synchronized(lock) {
            if (closed) return emptyList()
            closed = true
            exhaustedTask = null
            shutdownLanes += current
            shutdownLanes += retired
            shutdownLanes.toList()
        }
        return lanes.flatMap { lane -> lane.shutdownNow() }
    }

    /** Waits against one shared bound after [shutdownNow]; an open lane cannot terminate. */
    fun awaitTermination(timeoutMs: Long): Boolean {
        require(timeoutMs >= 0) { "bounded async termination timeout must not be negative" }
        val lanes = synchronized(lock) {
            if (!closed) return false
            shutdownLanes.toList()
        }
        val timeoutNanos = TimeUnit.MILLISECONDS.toNanos(timeoutMs)
        val startedAtNanos = System.nanoTime()
        return lanes.all { lane ->
            val elapsedNanos = (System.nanoTime() - startedAtNanos).coerceAtLeast(0)
            val remainingNanos = (timeoutNanos - elapsedNanos).coerceAtLeast(0)
            lane.awaitTermination(remainingNanos, TimeUnit.NANOSECONDS)
        }
    }

    private fun rotateCurrentLocked() {
        val previous = current
        val replacement = newExecutionLane()
        current = replacement
        exhaustedTask = null
        retired += previous
        previous.shutdownNow().forEach { queued ->
            val task = queued as? AndroidBoundedAsyncTask ?: return@forEach
            if (!task.isPendingBeforeRun()) {
                return@forEach
            }
            try {
                task.bindExecutionLane(replacement)
                replacement.execute(task)
            } catch (_: RejectedExecutionException) {
                task.cancelBeforeRun()
            }
        }
    }

    private fun reapTerminatedLocked() {
        retired.removeAll(ThreadPoolExecutor::isTerminated)
    }

    private fun newExecutionLane(): ThreadPoolExecutor = newAndroidBoundedSingleThreadLane(
        name = threadName,
        queueCapacity = queueCapacity,
    )
}

internal fun newAndroidBoundedSingleThreadLane(
    name: String,
    queueCapacity: Int,
): ThreadPoolExecutor {
    require(name.isNotBlank()) { "bounded async lane name is required" }
    require(queueCapacity > 0) { "bounded async lane queue capacity must be positive" }
    return ThreadPoolExecutor(
        1,
        1,
        0,
        TimeUnit.MILLISECONDS,
        ArrayBlockingQueue(queueCapacity),
        { runnable -> Thread(runnable, name).apply { isDaemon = true } },
        ThreadPoolExecutor.AbortPolicy(),
    )
}

internal interface AndroidBoundedDeadlineHandle {
    /** Cancels before execution when possible and waits at most [timeoutMs] for an active action. */
    fun cancelAndAwait(timeoutMs: Long): Boolean
}

/** A one-thread deadline scheduler whose priority queue has a hard capacity. */
internal class AndroidBoundedDeadlineLane(
    name: String,
    private val capacity: Int,
) : AutoCloseable {
    private val lock = ReentrantLock()
    private val changed = lock.newCondition()
    private val nextSequence = AtomicLong(0)
    private val queue = PriorityQueue<DeadlineTask>()
    // Bridges dequeue to action start so shutdown/cancel can still fence a removed task.
    private var claimed: DeadlineTask? = null
    private var closed = false

    init {
        require(capacity > 0) { "capacity must be positive" }
    }

    private val worker = Thread(::runLoop, name).apply {
        isDaemon = true
        start()
    }

    fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = lock.withLock {
        if (closed || queue.size >= capacity) {
            return null
        }
        val delayNanos = TimeUnit.MILLISECONDS.toNanos(delayMs.coerceAtLeast(0))
        val now = System.nanoTime()
        val deadlineNanos = if (now > Long.MAX_VALUE - delayNanos) Long.MAX_VALUE else now + delayNanos
        val task = DeadlineTask(
            deadlineNanos = deadlineNanos,
            sequence = nextSequence.incrementAndGet(),
            action = action,
        )
        queue += task
        changed.signal()
        object : AndroidBoundedDeadlineHandle {
            override fun cancelAndAwait(timeoutMs: Long): Boolean {
                require(timeoutMs >= 0) { "deadline cancellation timeout must not be negative" }
                val cancelledBeforeRun = lock.withLock {
                    if (task.cancelled.compareAndSet(false, true)) {
                        queue.remove(task)
                        if (claimed === task) {
                            claimed = null
                        }
                        changed.signal()
                        true
                    } else {
                        false
                    }
                }
                if (cancelledBeforeRun) task.finished.countDown()
                if (worker === Thread.currentThread()) {
                    return true
                }
                return awaitFinished(task, timeoutMs)
            }
        }
    }

    private fun runLoop() {
        while (true) {
            val task = takeNext() ?: return
            if (!beginClaimed(task)) {
                continue
            }
            try {
                task.action()
            } catch (_: Throwable) {
                // One failed deadline action must not terminate processing for other tasks.
            } finally {
                task.finished.countDown()
            }
        }
    }

    private fun takeNext(): DeadlineTask? = lock.withLock {
        while (true) {
            if (closed) {
                return null
            }
            val next = queue.peek()
            if (next == null) {
                changed.await()
                continue
            }
            if (next.cancelled.get()) {
                queue.remove()
                continue
            }
            val remaining = next.deadlineNanos - System.nanoTime()
            if (remaining <= 0) {
                check(claimed == null) { "deadline worker claimed more than one task" }
                return queue.remove().also { claimed = it }
            }
            changed.awaitNanos(remaining)
        }
        @Suppress("UNREACHABLE_CODE")
        null
    }

    fun shutdownNow() {
        lock.withLock {
            if (closed) {
                return
            }
            closed = true
            claimed?.let { task ->
                if (task.cancelled.compareAndSet(false, true)) {
                    task.finished.countDown()
                }
            }
            claimed = null
            queue.forEach { task ->
                if (task.cancelled.compareAndSet(false, true)) {
                    task.finished.countDown()
                }
            }
            queue.clear()
            changed.signalAll()
        }
    }

    override fun close() = shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean {
        if (worker === Thread.currentThread()) {
            return false
        }
        if (timeoutMs <= 0) {
            return !worker.isAlive
        }
        worker.join(timeoutMs)
        return !worker.isAlive
    }

    private fun beginClaimed(task: DeadlineTask): Boolean = lock.withLock {
        if (claimed !== task) {
            return false
        }
        claimed = null
        if (closed || !task.cancelled.compareAndSet(false, true)) {
            task.finished.countDown()
            false
        } else {
            true
        }
    }

    private fun awaitFinished(task: DeadlineTask, timeoutMs: Long): Boolean {
        var interrupted = false
        try {
            val timeoutNanos = TimeUnit.MILLISECONDS.toNanos(timeoutMs)
            val startedAtNanos = System.nanoTime()
            var remainingNanos = timeoutNanos
            while (true) {
                try {
                    return task.finished.await(remainingNanos, TimeUnit.NANOSECONDS)
                } catch (_: InterruptedException) {
                    interrupted = true
                    val elapsedNanos = (System.nanoTime() - startedAtNanos).coerceAtLeast(0)
                    remainingNanos = (timeoutNanos - elapsedNanos).coerceAtLeast(0)
                }
            }
        } finally {
            if (interrupted) Thread.currentThread().interrupt()
        }
    }

    private class DeadlineTask(
        val deadlineNanos: Long,
        val sequence: Long,
        val action: () -> Unit,
        val cancelled: AtomicBoolean = AtomicBoolean(false),
        val finished: CountDownLatch = CountDownLatch(1),
    ) : Comparable<DeadlineTask> {
        override fun compareTo(other: DeadlineTask): Int {
            val byDeadline = deadlineNanos.compareTo(other.deadlineNanos)
            return if (byDeadline != 0) byDeadline else sequence.compareTo(other.sequence)
        }
    }
}

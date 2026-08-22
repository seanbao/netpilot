package app.netpilot.android

import app.netpilot.contract.v1.RequestEnvelope
import com.google.protobuf.InvalidProtocolBufferException
import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.Semaphore
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference

internal enum class AndroidControlV1Admission {
    ACCEPTED,
    REJECTED_CAPACITY,
    REJECTED_CLOSED,
}

private enum class AndroidControlV1ProcessTaskState {
    PENDING,
    RUNNING,
    FINISHED,
    CANCELLED,
}

private val AndroidControlV1ProviderExecutionLane = AndroidBoundedReplaceableExecutionLane(
    threadName = "netpilot-control-v1-execution",
    // Normal startup submits language preferences, mutation recovery, profile state,
    // notification state, and tunnel state concurrently.
    queueCapacity = 9,
)

private val AndroidControlV1PathProbeExecutionLane = AndroidBoundedReplaceableExecutionLane(
    threadName = "netpilot-control-v1-path-probe",
    queueCapacity = 2,
)

// Host control must remain reachable while Core/provider work is blocked. These process-owned
// lanes each have one running/queued admission per coordinator and bounded retirement, just like
// the ordinary provider lane. Keeping Stop separate also fences a stalled runtime snapshot read.
private val AndroidControlV1StopExecutionLane = AndroidBoundedReplaceableExecutionLane(
    threadName = "netpilot-control-v1-stop",
    queueCapacity = 1,
)

private val AndroidControlV1HostReadExecutionLane = AndroidBoundedReplaceableExecutionLane(
    threadName = "netpilot-control-v1-host-read",
    queueCapacity = 1,
)

private enum class AndroidControlV1DispatchLane {
    Fast,
    Provider,
    PathProbe,
    Stop,
    HostRead,
}

/**
 * Owns the asynchronous Android host boundary for control.v1.
 *
 * Provider work is isolated from Flutter's serial task queue. A separate bounded fast lane handles
 * decoding failures, negotiation, and cancellation. Deadline and provider lanes only claim an
 * exact terminal response; a separately supervised reply owner invokes Flutter callbacks. A
 * timed-out provider is deliberately allowed to finish so the dispatcher's request and idempotency
 * ledgers reach their terminal state.
 */
internal class AndroidControlV1HostCoordinator(
    dispatcher: AndroidControlV1Dispatcher? = null,
    private val nowMs: () -> Long = System::currentTimeMillis,
    fastQueueCapacity: Int = FAST_QUEUE_CAPACITY,
    maxAdmittedRequests: Int = MAX_ADMITTED_REQUESTS,
    private val deferredDispatcherLoader: (() -> AndroidControlV1Dispatcher)? = null,
    private val bootstrapFailureReporter: (Throwable) -> Unit = {},
    private val requestCopy: (ByteArray) -> ByteArray = { bytes -> bytes.copyOf() },
    replyStartGraceMs: Long = REPLY_START_GRACE_MS,
    replyRunningTimeoutMs: Long = REPLY_RUNNING_TIMEOUT_MS,
) : AutoCloseable {
    private val lifecycleLock = Any()
    private val replyDispatchLock = Any()
    private val closed = AtomicBoolean(false)
    private val nextRequest = AtomicLong(0)
    private val closeDrain = AtomicReference<CountDownLatch?>()
    private val admissionPermits = Semaphore(maxAdmittedRequests)
    // Keep one total-admission slot available for negotiation/cancellation and
    // malformed-request handling even when every serial provider slot is busy.
    private val providerAdmissionPermits = Semaphore((maxAdmittedRequests - 1).coerceAtLeast(0))
    private val stopAdmissionPermits = Semaphore(1)
    private val hostReadAdmissionPermits = Semaphore(1)
    private val pending = mutableMapOf<Long, PendingRequest>()
    private val loadedDispatcher = AtomicReference(dispatcher)
    private val dispatcherLoadLock = Any()
    private val fastLane = newAndroidBoundedSingleThreadLane(
        name = "netpilot-control-v1-fast",
        queueCapacity = fastQueueCapacity,
    )
    private val deadlineLane = AndroidBoundedDeadlineLane(
        name = "netpilot-control-v1-deadline",
        capacity = maxAdmittedRequests + RESERVED_HOST_CONTROL_CAPACITY,
    )
    private val replyOwner = AndroidControlV1ReplyOwner(
        capacity = maxAdmittedRequests + RESERVED_HOST_CONTROL_CAPACITY,
        startGraceMs = replyStartGraceMs,
        runningTimeoutMs = replyRunningTimeoutMs,
    )

    init {
        require(fastQueueCapacity > 0) { "fastQueueCapacity must be positive" }
        require(maxAdmittedRequests > 1) { "maxAdmittedRequests must leave one fast-lane slot" }
        require((dispatcher == null) != (deferredDispatcherLoader == null)) {
            "control.v1 coordinator requires exactly one eager dispatcher or deferred loader"
        }
    }

    fun submit(
        requestBytes: ByteArray?,
        reply: (ByteArray) -> Unit,
    ): AndroidControlV1Admission {
        val ownedRequest = requestBytes?.let(requestCopy)
        val lane = dispatchLane(ownedRequest)
        val result = synchronized(lifecycleLock) {
            if (closed.get()) {
                AdmissionResult(
                    AndroidControlV1Admission.REJECTED_CLOSED,
                    closedReply(ownedRequest, reply),
                )
            } else if (!tryAcquireAdmission(lane)) {
                AdmissionResult(
                    AndroidControlV1Admission.REJECTED_CAPACITY,
                    capacityReply(ownedRequest, reply),
                )
            } else {
                admit(ownedRequest, reply, lane)
            }
        }
        result.terminalReply?.let(::dispatchTerminalReply)
        return result.admission
    }

    private fun admit(
        requestBytes: ByteArray?,
        reply: (ByteArray) -> Unit,
        dispatchLane: AndroidControlV1DispatchLane,
    ): AdmissionResult {
        val requestNumber = nextRequest.incrementAndGet()
        val pendingRequest = PendingRequest(
            number = requestNumber,
            requestBytes = requestBytes,
            reply = reply,
            releaseAdmission = { releaseAdmission(dispatchLane) },
        )
        pending[requestNumber] = pendingRequest

        val task = DispatchTask(pendingRequest, dispatchLane)
        val deadline = deadlineLane.schedule(effectiveDeadlineDelayMs(requestBytes)) {
            val correlationBytes = pendingRequest.copyRequestBytes()
            try {
                dispatchPendingReply(
                    pendingRequest,
                    AndroidControlV1Dispatcher.transportDeadlineExceededResponse(
                        correlationBytes,
                        nowMs(),
                    ),
                )
            } finally {
                correlationBytes?.fill(0)
                pendingRequest.clearRequestBytes()
            }
            executionLane(dispatchLane)?.recoverAfterUnresponsiveTask(task)
        }
        if (deadline == null) {
            val correlationBytes = pendingRequest.copyRequestBytes()
            task.cancelBeforeRun()
            return if (closed.get()) {
                AdmissionResult(
                    AndroidControlV1Admission.REJECTED_CLOSED,
                    closedReply(correlationBytes, reply),
                )
            } else {
                AdmissionResult(
                    AndroidControlV1Admission.REJECTED_CAPACITY,
                    capacityReply(correlationBytes, reply),
                )
            }
        }
        pendingRequest.installDeadline(deadline)

        pendingRequest.installCloseAction(
            cancelPending = {
                when (dispatchLane) {
                    AndroidControlV1DispatchLane.Fast -> fastLane.remove(task)
                    AndroidControlV1DispatchLane.Provider,
                    AndroidControlV1DispatchLane.PathProbe,
                    AndroidControlV1DispatchLane.Stop,
                    AndroidControlV1DispatchLane.HostRead,
                    -> executionLane(dispatchLane)?.remove(task)
                }
                task.cancelBeforeRun()
            },
            retireRunning = {
                task.interruptIfRunning()
                executionLane(dispatchLane)?.recoverAfterUnresponsiveTask(task)
            },
        )
        return try {
            when (dispatchLane) {
                AndroidControlV1DispatchLane.Fast -> fastLane.execute(task)
                AndroidControlV1DispatchLane.Provider,
                AndroidControlV1DispatchLane.PathProbe,
                AndroidControlV1DispatchLane.Stop,
                AndroidControlV1DispatchLane.HostRead,
                -> requireNotNull(executionLane(dispatchLane)).execute(task)
            }
            AdmissionResult(AndroidControlV1Admission.ACCEPTED)
        } catch (_: RejectedExecutionException) {
            val correlationBytes = pendingRequest.copyRequestBytes()
            task.cancelBeforeRun()
            if (closed.get()) {
                AdmissionResult(
                    AndroidControlV1Admission.REJECTED_CLOSED,
                    TerminalReplyTask(requestNumber = pendingRequest.number) {
                        try {
                            pendingRequest.claimTerminalReply(
                                AndroidControlV1Dispatcher.transportUnavailableResponse(
                                    correlationBytes,
                                    "control.v1 host is closed",
                                    nowMs(),
                                ),
                            )
                        } finally {
                            correlationBytes?.fill(0)
                        }
                    },
                )
            } else {
                AdmissionResult(
                    AndroidControlV1Admission.REJECTED_CAPACITY,
                    TerminalReplyTask(requestNumber = pendingRequest.number) {
                        try {
                            pendingRequest.claimTerminalReply(
                                AndroidControlV1Dispatcher.transportUnavailableResponse(
                                    correlationBytes,
                                    "control.v1 host capacity is exhausted",
                                    nowMs(),
                                ),
                            )
                        } finally {
                            correlationBytes?.fill(0)
                        }
                    },
                )
            }
        }
    }

    private fun dispatchLane(requestBytes: ByteArray?): AndroidControlV1DispatchLane {
        if (
            requestBytes == null ||
            requestBytes.isEmpty() ||
            requestBytes.size > AndroidControlV1Dispatcher.MAX_REQUEST_BYTES
        ) {
            return AndroidControlV1DispatchLane.Fast
        }
        return try {
            val request = RequestEnvelope.parseFrom(requestBytes)
            if (request.requestCase != RequestEnvelope.RequestCase.EXECUTE) {
                AndroidControlV1DispatchLane.Fast
            } else if (!request.hasDeadlineUnixMs()) {
                AndroidControlV1DispatchLane.Fast
            } else {
                val now = nowMs()
                val invalidDeadline = request.deadlineUnixMs <= now ||
                    saturatedSubtract(request.deadlineUnixMs, now) >
                    AndroidControlV1Dispatcher.MAX_DEADLINE_AHEAD_MS
                when {
                    invalidDeadline -> AndroidControlV1DispatchLane.Fast
                    request.execute.operationCase.hostControlExecutionClass() ==
                        AndroidControlV1ExecutionClass.Stop -> AndroidControlV1DispatchLane.Stop
                    request.execute.operationCase.hostControlExecutionClass() ==
                        AndroidControlV1ExecutionClass.HostRead -> AndroidControlV1DispatchLane.HostRead
                    request.execute.operationCase ==
                        app.netpilot.contract.v1.ExecuteRequest.OperationCase.PROBE_PATHS ->
                        AndroidControlV1DispatchLane.PathProbe
                    else -> AndroidControlV1DispatchLane.Provider
                }
            }
        } catch (_: InvalidProtocolBufferException) {
            AndroidControlV1DispatchLane.Fast
        }
    }

    private fun executionLane(
        lane: AndroidControlV1DispatchLane,
    ): AndroidBoundedReplaceableExecutionLane? = when (lane) {
        AndroidControlV1DispatchLane.Fast -> null
        AndroidControlV1DispatchLane.Provider -> AndroidControlV1ProviderExecutionLane
        AndroidControlV1DispatchLane.PathProbe -> AndroidControlV1PathProbeExecutionLane
        AndroidControlV1DispatchLane.Stop -> AndroidControlV1StopExecutionLane
        AndroidControlV1DispatchLane.HostRead -> AndroidControlV1HostReadExecutionLane
    }

    private fun effectiveDeadlineDelayMs(requestBytes: ByteArray?): Long {
        val now = nowMs()
        val requestedDeadline = if (
            requestBytes != null &&
            requestBytes.isNotEmpty() &&
            requestBytes.size <= AndroidControlV1Dispatcher.MAX_REQUEST_BYTES
        ) {
            try {
                RequestEnvelope.parseFrom(requestBytes)
                    .takeIf(RequestEnvelope::hasDeadlineUnixMs)
                    ?.deadlineUnixMs
            } catch (_: InvalidProtocolBufferException) {
                null
            }
        } else {
            null
        }
        val deadline = requestedDeadline ?: saturatedAdd(
            now,
            AndroidControlV1Dispatcher.DEFAULT_DEADLINE_MS.toLong(),
        )
        if (deadline <= now) {
            return 0
        }
        return saturatedSubtract(deadline, now)
            .coerceAtMost(AndroidControlV1Dispatcher.MAX_DEADLINE_AHEAD_MS)
    }

    private fun complete(pendingRequest: PendingRequest) {
        val removed = synchronized(lifecycleLock) {
            pending.remove(pendingRequest.number) != null
        }
        if (!removed) {
            return
        }
        pendingRequest.cancelDeadline()
        pendingRequest.clearRequestBytes()
        pendingRequest.releaseAdmissionOnce()
        closeDrain.get()?.countDown()
    }

    private fun tryAcquireAdmission(lane: AndroidControlV1DispatchLane): Boolean {
        if (lane == AndroidControlV1DispatchLane.Stop) return stopAdmissionPermits.tryAcquire()
        if (lane == AndroidControlV1DispatchLane.HostRead) return hostReadAdmissionPermits.tryAcquire()
        val provider = lane != AndroidControlV1DispatchLane.Fast
        if (provider && !providerAdmissionPermits.tryAcquire()) {
            return false
        }
        if (admissionPermits.tryAcquire()) {
            return true
        }
        if (provider) {
            providerAdmissionPermits.release()
        }
        return false
    }

    private fun releaseAdmission(lane: AndroidControlV1DispatchLane) {
        if (lane == AndroidControlV1DispatchLane.Stop) {
            stopAdmissionPermits.release()
            return
        }
        if (lane == AndroidControlV1DispatchLane.HostRead) {
            hostReadAdmissionPermits.release()
            return
        }
        admissionPermits.release()
        if (lane != AndroidControlV1DispatchLane.Fast) {
            providerAdmissionPermits.release()
        }
    }

    private fun dispatchTerminalReply(task: TerminalReplyTask) {
        val action = task.prepare() ?: return
        dispatchReply(task.requestNumber, action)
    }

    private fun dispatchPendingReply(
        pendingRequest: PendingRequest,
        response: ByteArray,
    ) {
        synchronized(replyDispatchLock) {
            val action = pendingRequest.claimTerminalReply(response) ?: return
            replyOwner.dispatch(pendingRequest.number, action)
        }
    }

    private fun dispatchReply(
        requestNumber: Long,
        action: AndroidControlV1ReplyAction,
    ) {
        synchronized(replyDispatchLock) {
            replyOwner.dispatch(requestNumber, action)
        }
    }

    private fun capacityReply(
        requestBytes: ByteArray?,
        reply: (ByteArray) -> Unit,
    ): TerminalReplyTask = TerminalReplyTask(requestNumber = 0L) {
        val response = try {
            AndroidControlV1Dispatcher.transportUnavailableResponse(
                requestBytes,
                "control.v1 host capacity is exhausted",
                nowMs(),
            )
        } finally {
            requestBytes?.fill(0)
        }
        ByteArrayReplyAction(response, reply)
    }

    private fun closedReply(
        requestBytes: ByteArray?,
        reply: (ByteArray) -> Unit,
    ): TerminalReplyTask = TerminalReplyTask(requestNumber = 0L) {
        val response = try {
            AndroidControlV1Dispatcher.transportUnavailableResponse(
                requestBytes,
                "control.v1 host is closed",
                nowMs(),
            )
        } finally {
            requestBytes?.fill(0)
        }
        ByteArrayReplyAction(response, reply)
    }

    /** The deferred loader is reachable only from a coordinator dispatch task. */
    private fun exchangeOnBackgroundLane(requestBytes: ByteArray?): ByteArray {
        val dispatcher = try {
            loadDispatcher()
        } catch (failure: Throwable) {
            runCatching { bootstrapFailureReporter(failure) }
            return AndroidControlV1Dispatcher.transportUnavailableResponse(
                requestBytes,
                "control.v1 platform bootstrap failed",
                nowMs(),
            )
        }
        return dispatcher.exchange(requestBytes)
    }

    /** Successful construction is cached; a failed all-or-nothing bootstrap remains retryable. */
    private fun loadDispatcher(): AndroidControlV1Dispatcher {
        loadedDispatcher.get()?.let { return it }
        return synchronized(dispatcherLoadLock) {
            loadedDispatcher.get()?.let { return@synchronized it }
            val loaded = requireNotNull(deferredDispatcherLoader) {
                "control.v1 deferred dispatcher loader is absent"
            }.invoke()
            loadedDispatcher.set(loaded)
            loaded
        }
    }

    override fun close() {
        val admitted = synchronized(lifecycleLock) {
            if (!closed.compareAndSet(false, true)) {
                return
            }
            pending.values.toList().also { requests ->
                closeDrain.set(CountDownLatch(requests.size))
            }
        }

        admitted.forEach { request ->
            val correlationBytes = request.copyRequestBytes()
            try {
                dispatchPendingReply(
                    request,
                    AndroidControlV1Dispatcher.transportUnavailableResponse(
                        correlationBytes,
                        "control.v1 host is closed",
                        nowMs(),
                    ),
                )
            } finally {
                correlationBytes?.fill(0)
            }
        }
        deadlineLane.close()
        admitted.forEach { request ->
            request.cancelDeadline()
            request.clearRequestBytes()
        }
        // Cancel every queued task before retiring the running provider lane. This prevents work
        // owned by the detached Activity from racing onto the replacement during queue migration.
        admitted.forEach(PendingRequest::cancelPendingDispatchOnClose)
        admitted.forEach(PendingRequest::retireRunningDispatchOnClose)
        fastLane.shutdownNow().forEach(::finishDroppedTask)
        synchronized(replyDispatchLock) { replyOwner.seal() }
    }

    internal fun awaitTermination(timeoutMs: Long): Boolean {
        val deadlineNanos = saturatedAdd(
            System.nanoTime(),
            TimeUnit.MILLISECONDS.toNanos(timeoutMs.coerceAtLeast(0)),
        )
        if (closeDrain.get()?.await(remainingMillis(deadlineNanos), TimeUnit.MILLISECONDS) == false) {
            return false
        }
        if (!fastLane.awaitTermination(remainingMillis(deadlineNanos), TimeUnit.MILLISECONDS)) {
            return false
        }
        if (!deadlineLane.awaitTermination(remainingMillis(deadlineNanos))) {
            return false
        }
        return replyOwner.awaitTermination(remainingMillis(deadlineNanos))
    }

    private fun remainingMillis(deadlineNanos: Long): Long {
        val remaining = saturatedSubtract(deadlineNanos, System.nanoTime())
        if (remaining <= 0) {
            return 0
        }
        return TimeUnit.NANOSECONDS.toMillis(remaining).coerceAtLeast(1)
    }

    private fun finishDroppedTask(task: Runnable) {
        (task as? DispatchTask)?.cancelBeforeRun()
    }

    private inner class DispatchTask(
        private val pendingRequest: PendingRequest,
        private val dispatchLane: AndroidControlV1DispatchLane,
    ) : AndroidBoundedAsyncTask {
        private val dispatchRequestBytes = pendingRequest.copyRequestBytes()
        private val state = AtomicReference(AndroidControlV1ProcessTaskState.PENDING)
        private val lane = AtomicReference<ThreadPoolExecutor?>()

        override fun run() {
            val started = state.compareAndSet(
                AndroidControlV1ProcessTaskState.PENDING,
                AndroidControlV1ProcessTaskState.RUNNING,
            )
            if (!started) {
                return
            }
            val currentThread = Thread.currentThread()
            runner.set(currentThread)
            if (closed.get()) {
                currentThread.interrupt()
            }
            try {
                // Always let exchange return, even after the reply deadline won. Dispatcher finalizers
                // are responsible for completing request and mutation journal state.
                dispatchPendingReply(
                    pendingRequest,
                    exchangeOnBackgroundLane(dispatchRequestBytes),
                )
            } finally {
                dispatchRequestBytes?.fill(0)
                state.set(AndroidControlV1ProcessTaskState.FINISHED)
                runner.compareAndSet(currentThread, null)
                executionLane(dispatchLane)?.taskFinished(this)
                complete(pendingRequest)
            }
        }

        override fun bindExecutionLane(lane: ThreadPoolExecutor) {
            this.lane.set(lane)
        }

        override fun executionLane(): ThreadPoolExecutor? = lane.get()

        override fun isPendingBeforeRun(): Boolean =
            state.get() == AndroidControlV1ProcessTaskState.PENDING

        override fun isRunning(): Boolean =
            state.get() == AndroidControlV1ProcessTaskState.RUNNING

        override fun cancelBeforeRun() {
            val cancelled = state.compareAndSet(
                AndroidControlV1ProcessTaskState.PENDING,
                AndroidControlV1ProcessTaskState.CANCELLED,
            )
            if (cancelled) {
                dispatchRequestBytes?.fill(0)
                complete(pendingRequest)
            }
        }

        override fun interruptIfRunning() {
            if (isRunning()) {
                runner.get()?.interrupt()
            }
        }

        private val runner = AtomicReference<Thread?>()
    }

    private class TerminalReplyTask(
        val requestNumber: Long,
        private val prepareAction: () -> AndroidControlV1ReplyAction?,
    ) {
        private val prepared = AtomicBoolean(false)

        fun prepare(): AndroidControlV1ReplyAction? = if (prepared.compareAndSet(false, true)) {
            runCatching(prepareAction).getOrNull()
        } else {
            null
        }
    }

    private class ByteArrayReplyAction(
        private val response: ByteArray,
        private val reply: (ByteArray) -> Unit,
    ) : AndroidControlV1ReplyAction {
        private val released = AtomicBoolean(false)

        override fun deliver() {
            check(!released.get()) { "control.v1 reply payload was already released" }
            try {
                reply(response)
            } finally {
                release()
            }
        }

        override fun discardBeforeDelivery() = release()

        private fun release() {
            if (released.compareAndSet(false, true)) response.fill(0)
        }
    }

    private class PendingRequest(
        val number: Long,
        requestBytes: ByteArray?,
        private val reply: (ByteArray) -> Unit,
        private val releaseAdmission: () -> Unit,
    ) {
        private val requestLock = Any()
        private var ownedRequestBytes: ByteArray? = requestBytes
        private val replied = AtomicBoolean(false)
        private val admissionReleased = AtomicBoolean(false)
        private val deadline = AtomicReference<AndroidBoundedDeadlineHandle?>()
        private val closeAction = AtomicReference<CloseAction?>(null)

        fun installDeadline(handle: AndroidBoundedDeadlineHandle) {
            check(deadline.compareAndSet(null, handle)) { "deadline was already installed" }
        }

        fun cancelDeadline() {
            deadline.getAndSet(null)?.cancelAndAwait(DEADLINE_CANCELLATION_TIMEOUT_MS)
        }

        fun copyRequestBytes(): ByteArray? = synchronized(requestLock) {
            ownedRequestBytes?.copyOf()
        }

        fun clearRequestBytes() {
            synchronized(requestLock) {
                ownedRequestBytes?.fill(0)
                ownedRequestBytes = null
            }
        }

        fun releaseAdmissionOnce() {
            if (admissionReleased.compareAndSet(false, true)) {
                releaseAdmission()
            }
        }

        fun installCloseAction(
            cancelPending: () -> Unit,
            retireRunning: () -> Unit,
        ) {
            check(
                closeAction.compareAndSet(
                    null,
                    CloseAction(cancelPending, retireRunning),
                ),
            ) { "close action was already installed" }
        }

        fun cancelPendingDispatchOnClose() {
            closeAction.get()?.cancelPending?.invoke()
        }

        fun retireRunningDispatchOnClose() {
            closeAction.getAndSet(null)?.retireRunning?.invoke()
        }

        fun claimTerminalReply(response: ByteArray): AndroidControlV1ReplyAction? {
            if (!replied.compareAndSet(false, true)) {
                response.fill(0)
                return null
            }
            return ByteArrayReplyAction(response, reply)
        }

        private data class CloseAction(
            val cancelPending: () -> Unit,
            val retireRunning: () -> Unit,
        )
    }

    private companion object {
        const val FAST_QUEUE_CAPACITY = 8
        const val MAX_ADMITTED_REQUESTS = 11
        const val RESERVED_HOST_CONTROL_CAPACITY = 2
        const val REPLY_START_GRACE_MS = 500L
        const val REPLY_RUNNING_TIMEOUT_MS = 2_000L
        private const val DEADLINE_CANCELLATION_TIMEOUT_MS = 100L

        fun saturatedAdd(value: Long, increment: Long): Long =
            if (increment > 0 && value > Long.MAX_VALUE - increment) Long.MAX_VALUE else value + increment

        fun saturatedSubtract(value: Long, decrement: Long): Long =
            if (decrement < 0 && value > Long.MAX_VALUE + decrement) {
                Long.MAX_VALUE
            } else if (decrement > 0 && value < Long.MIN_VALUE + decrement) {
                Long.MIN_VALUE
            } else {
                value - decrement
            }
    }

    private data class AdmissionResult(
        val admission: AndroidControlV1Admission,
        val terminalReply: TerminalReplyTask? = null,
    )
}

package app.netpilot.android

import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.locks.ReentrantLock
import kotlin.concurrent.withLock

internal data class AndroidTunnelNativeWorkerState(
    val operationActive: Boolean,
    val activeOperation: String,
    val cancelling: Boolean,
    val restartRequired: Boolean,
    val reason: String,
    /** Accepted operation work, including both queued and currently executing work. */
    val acceptedOperationCount: Int = if (operationActive) 1 else 0,
    val shutdown: Boolean = false,
)

internal interface AndroidTunnelNativeDispatcher {
    /**
     * Ordered start/reload lane. Rejects new work while a cancelled native call is unresolved.
     *
     * Returning true transfers one exact terminal obligation to the dispatcher: it must either run
     * [action], or invoke [onDiscardedBeforeStart] exactly once if cancellation, shutdown, or an
     * internal lane failure discards the accepted task before [action] begins.
     */
    fun dispatchOperation(
        name: String,
        onDiscardedBeforeStart: (String) -> Unit = {},
        action: () -> Unit,
    ): Boolean

    /** Invalidates queued work and fences new operations until the active native call returns. */
    fun cancelOutstandingOperations(reason: String): Long

    /** Releases only the exact cleanup barrier that established this generation. */
    fun completeCancellation(generation: Long)

    /** Waits for every accepted queued/running operation without self-deadlocking the active one. */
    fun awaitOperationQuiescence(timeoutMs: Long): Boolean

    /** Makes all later native operations fail closed until Android creates a new process. */
    fun markRestartRequired(reason: String)

    fun state(): AndroidTunnelNativeWorkerState
}

/**
 * One ordered lane owns embedded-engine start/reload work. Cancellation advances an epoch, drops queued
 * work and rejects later operations until the in-flight call returns. Physical cleanup is owned
 * by the bounded process cleanup owner, so this worker exposes no independent cancellation lane.
 * If cleanup cannot prove quiescence, [markRestartRequired] permanently poisons the process-wide
 * worker instead of running a second native operation concurrently with an unknown engine call.
 */
internal class AndroidTunnelNativeWorker(
    private val operationExecutor: ExecutorService = singleExecutor("netpilot-tunnel-native"),
    private val reportFailure: (String, Throwable) -> Unit = { _, error -> throw error },
) : AndroidTunnelNativeDispatcher {
    private val stateLock = ReentrantLock()
    private val stateChanged = stateLock.newCondition()
    private val operationThread = ThreadLocal<Long?>()
    private var operationEpoch = 0L
    private var nextOperationID = 0L
    /**
     * Every operation reserved for submission and accepted by this worker.
     *
     * An ID enters this set before [ExecutorService.execute] so a queued task is visible to a
     * concurrent quiescence waiter. Submission rejection, cancellation/shutdown before start, and
     * the operation's final block each remove the same ID through one idempotent path.
     */
    private val acceptedOperationIDs = linkedSetOf<Long>()
    private val discardCallbacks = linkedMapOf<Long, (String) -> Unit>()
    private var activeOperationID: Long? = null
    private var activeOperationName = ""
    private var cancelling = false
    private var cancellationGeneration = 0L
    private var completionRequestedGeneration = 0L
    private var restartRequired = false
    private var shutdown = false
    private var reason = ""

    override fun dispatchOperation(
        name: String,
        onDiscardedBeforeStart: (String) -> Unit,
        action: () -> Unit,
    ): Boolean {
        val admission = stateLock.withLock {
            if (shutdown || restartRequired || cancelling) {
                null
            } else {
                nextOperationID += 1
                OperationAdmission(nextOperationID, operationEpoch, name).also {
                    check(acceptedOperationIDs.add(it.id)) {
                        "native operation admission ID was already accepted"
                    }
                    check(discardCallbacks.put(it.id, onDiscardedBeforeStart) == null) {
                        "native operation admission callback was already accepted"
                    }
                    stateChanged.signalAll()
                }
            }
        }
        if (admission == null) {
            reportFailure(
                "operation:$name",
                IllegalStateException(state().reason.ifBlank { "native operation lane is unavailable" }),
            )
            return false
        }
        return try {
            operationExecutor.execute { runOperation(admission, action) }
            true
        } catch (error: RejectedExecutionException) {
            finishAcceptedOperation(admission.id)
            recordFailure("native operation executor rejected $name")
            reportFailure("operation:$name", error)
            false
        }
    }

    override fun cancelOutstandingOperations(reason: String): Long {
        val outcome = stateLock.withLock {
            if (shutdown) {
                CancellationOutcome(cancellationGeneration, emptyList())
            } else {
                operationEpoch += 1
                cancellationGeneration += 1
                completionRequestedGeneration = 0
                // This is also a barrier for native cleanup that runs while no operation is active.
                cancelling = true
                this.reason = reason
                val discarded = discardQueuedOperationsLocked(reason)
                stateChanged.signalAll()
                CancellationOutcome(cancellationGeneration, discarded)
            }
        }
        notifyDiscarded(outcome.discarded)
        return outcome.generation
    }

    override fun completeCancellation(generation: Long) {
        stateLock.withLock {
            if (
                shutdown ||
                generation <= 0 ||
                generation != cancellationGeneration ||
                restartRequired
            ) {
                return
            }
            if (acceptedOperationIDs.isEmpty()) {
                cancelling = false
                reason = ""
            } else {
                completionRequestedGeneration = generation
            }
            stateChanged.signalAll()
        }
    }

    override fun awaitOperationQuiescence(timeoutMs: Long): Boolean {
        require(timeoutMs >= 0) { "native operation quiescence timeout must not be negative" }
        val ownOperationID = operationThread.get()
        if (ownOperationID != null) {
            // Cleanup invoked by the operation itself cannot wait for its own finally block. It may
            // treat itself as quiescent only when no other accepted operation is queued.
            return stateLock.withLock {
                acceptedOperationIDs.all { operationID -> operationID == ownOperationID }
            }
        }
        var remaining = TimeUnit.MILLISECONDS.toNanos(timeoutMs)
        stateLock.withLock {
            while (acceptedOperationIDs.isNotEmpty() && remaining > 0) {
                remaining = stateChanged.awaitNanos(remaining)
            }
            return acceptedOperationIDs.isEmpty()
        }
    }

    override fun markRestartRequired(reason: String) {
        val discarded = stateLock.withLock {
            if (shutdown) {
                emptyList()
            } else {
                operationEpoch += 1
                restartRequired = true
                cancelling = true
                this.reason = reason
                discardQueuedOperationsLocked(reason).also {
                    stateChanged.signalAll()
                }
            }
        }
        notifyDiscarded(discarded)
    }

    /**
     * Permanently rejects new work, invalidates queued operations, and interrupts the owned lane.
     *
     * A running native call remains counted until its actual final block executes. A task dequeued
     * concurrently with shutdown either claims [activeOperationID] before this method's state
     * transition or observes that its accepted ID was discarded and becomes a no-op.
     */
    fun shutdownNow() {
        val outcome = stateLock.withLock {
            if (shutdown) {
                ShutdownOutcome(first = false, discarded = emptyList())
            } else {
                shutdown = true
                operationEpoch += 1
                cancelling = true
                completionRequestedGeneration = 0
                reason = SHUTDOWN_REASON
                val discarded = discardQueuedOperationsLocked(SHUTDOWN_REASON)
                stateChanged.signalAll()
                ShutdownOutcome(first = true, discarded = discarded)
            }
        }
        notifyDiscarded(outcome.discarded)
        if (!outcome.first) return
        operationExecutor.shutdownNow()
    }

    override fun state(): AndroidTunnelNativeWorkerState = stateLock.withLock {
        AndroidTunnelNativeWorkerState(
            operationActive = activeOperationID != null,
            activeOperation = activeOperationName,
            acceptedOperationCount = acceptedOperationIDs.size,
            cancelling = cancelling,
            restartRequired = restartRequired,
            shutdown = shutdown,
            reason = reason,
        )
    }

    private fun runOperation(admission: OperationAdmission, action: () -> Unit) {
        val decision = stateLock.withLock {
            if (
                admission.id !in acceptedOperationIDs ||
                shutdown ||
                restartRequired ||
                admission.epoch != operationEpoch
            ) {
                OperationStartDecision(OperationStart.Discarded, emptyList())
            } else if (activeOperationID != null) {
                val discarded = buildList {
                    discardAcceptedOperationLocked(
                        admission.id,
                        SINGLE_LANE_VIOLATION_REASON,
                    )?.let(::add)
                    addAll(discardQueuedOperationsLocked(SINGLE_LANE_VIOLATION_REASON))
                }
                operationEpoch += 1
                restartRequired = true
                cancelling = true
                reason = SINGLE_LANE_VIOLATION_REASON
                stateChanged.signalAll()
                OperationStartDecision(OperationStart.SingleLaneViolation, discarded)
            } else {
                activeOperationID = admission.id
                activeOperationName = admission.name
                OperationStartDecision(OperationStart.Admitted, emptyList())
            }
        }
        notifyDiscarded(decision.discarded)
        when (decision.start) {
            OperationStart.Admitted -> Unit
            OperationStart.Discarded -> {
                finishAcceptedOperation(admission.id)
                return
            }
            OperationStart.SingleLaneViolation -> {
                reportFailure(
                    "operation:${admission.name}",
                    IllegalStateException(SINGLE_LANE_VIOLATION_REASON),
                )
                return
            }
        }
        operationThread.set(admission.id)
        try {
            action()
        } catch (error: Throwable) {
            reportFailure("operation:${admission.name}", error)
        } finally {
            operationThread.remove()
            finishAcceptedOperation(admission.id)
        }
    }

    private fun finishAcceptedOperation(operationID: Long) {
        stateLock.withLock {
            val removed = acceptedOperationIDs.remove(operationID)
            discardCallbacks.remove(operationID)
            if (activeOperationID == operationID) {
                activeOperationID = null
                activeOperationName = ""
            }
            if (
                !shutdown &&
                !restartRequired &&
                acceptedOperationIDs.isEmpty() &&
                completionRequestedGeneration == cancellationGeneration
            ) {
                cancelling = false
                reason = ""
                completionRequestedGeneration = 0
            }
            if (removed) stateChanged.signalAll()
        }
    }

    /** Invalidates every accepted task that has not acquired the one active-operation slot. */
    private fun discardQueuedOperationsLocked(detail: String): List<DiscardedOperation> {
        val active = activeOperationID
        return acceptedOperationIDs
            .filter { operationID -> operationID != active }
            .mapNotNull { operationID -> discardAcceptedOperationLocked(operationID, detail) }
    }

    private fun discardAcceptedOperationLocked(
        operationID: Long,
        detail: String,
    ): DiscardedOperation? {
        if (!acceptedOperationIDs.remove(operationID)) return null
        val callback = checkNotNull(discardCallbacks.remove(operationID)) {
            "accepted native operation omitted its discard callback"
        }
        stateChanged.signalAll()
        return DiscardedOperation(operationID, callback, detail)
    }

    private fun notifyDiscarded(discarded: List<DiscardedOperation>) {
        discarded.forEach { operation ->
            runCatching { operation.callback(operation.detail) }
                .onFailure { failure ->
                    runCatching {
                        reportFailure("operation:${operation.operationID}:discard", failure)
                    }
                }
        }
    }

    private fun recordFailure(message: String) {
        stateLock.withLock {
            if (!shutdown && !restartRequired) reason = message
        }
    }

    private data class OperationAdmission(
        val id: Long,
        val epoch: Long,
        val name: String,
    )

    private data class DiscardedOperation(
        val operationID: Long,
        val callback: (String) -> Unit,
        val detail: String,
    )

    private data class CancellationOutcome(
        val generation: Long,
        val discarded: List<DiscardedOperation>,
    )

    private data class ShutdownOutcome(
        val first: Boolean,
        val discarded: List<DiscardedOperation>,
    )

    private data class OperationStartDecision(
        val start: OperationStart,
        val discarded: List<DiscardedOperation>,
    )

    private enum class OperationStart {
        Admitted,
        Discarded,
        SingleLaneViolation,
    }

    private companion object {
        const val SHUTDOWN_REASON = "native operation worker is shut down"
        const val SINGLE_LANE_VIOLATION_REASON =
            "native operation executor violated the single operation lane"

        fun singleExecutor(name: String): ExecutorService = Executors.newSingleThreadExecutor { runnable ->
            Thread(runnable, name).apply { isDaemon = true }
        }
    }
}

internal object AndroidNetpilotTunnelNativeWorker : AndroidTunnelNativeDispatcher {
    private val delegate = AndroidTunnelNativeWorker(
        reportFailure = { name, error ->
            NetpilotLog.e("TunnelNativeWorker", "native tunnel task failed: $name", error)
        },
    )

    override fun dispatchOperation(
        name: String,
        onDiscardedBeforeStart: (String) -> Unit,
        action: () -> Unit,
    ): Boolean = delegate.dispatchOperation(name, onDiscardedBeforeStart, action)

    override fun cancelOutstandingOperations(reason: String): Long =
        delegate.cancelOutstandingOperations(reason)

    override fun completeCancellation(generation: Long) = delegate.completeCancellation(generation)

    override fun awaitOperationQuiescence(timeoutMs: Long): Boolean =
        delegate.awaitOperationQuiescence(timeoutMs)

    override fun markRestartRequired(reason: String) = delegate.markRestartRequired(reason)

    override fun state(): AndroidTunnelNativeWorkerState = delegate.state()
}

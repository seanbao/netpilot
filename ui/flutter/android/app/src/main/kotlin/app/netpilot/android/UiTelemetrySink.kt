package app.netpilot.android

import java.util.ArrayDeque
import java.util.LinkedHashMap
import java.util.concurrent.CompletableFuture
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.locks.ReentrantLock
import kotlin.concurrent.withLock

/** Strongly typed UI heartbeat payload owned by the Android telemetry boundary. */
internal data class UiHeartbeatRequest(
    val clientTimeMS: Long,
    val sessionID: String,
    val sequence: Long,
    val tabIndex: Int = -1,
    val busy: Boolean = false,
    val busyPhase: String = "",
    val runtimeRefreshInProgress: Boolean = false,
    val startupSelfTestInProgress: Boolean = false,
    val exportDiagnosticsInProgress: Boolean = false,
    val lifecycle: String = "unknown",
    val tunnelStatus: String = "",
    val eventLoopLagMS: Long = 0L,
    val maxEventLoopLagMS: Long = 0L,
    val skippedCount: Long = 0L,
    val frameCount: Long = 0L,
    val frameSlowCount: Long = 0L,
    val frameFrozenCount: Long = 0L,
    val frameMaxBuildMS: Long = 0L,
    val frameMaxRasterMS: Long = 0L,
    val frameMaxTotalMS: Long = 0L,
    val frameLastSlowAt: Long = 0L,
    val inputPointerDownCount: Long = 0L,
    val inputPointerUpCount: Long = 0L,
    val inputPointerCancelCount: Long = 0L,
    val inputLastPointerDownAt: Long = 0L,
    val inputLastPointerUpAt: Long = 0L,
    val inputLastPointerCancelAt: Long = 0L,
    val inputLastPointerAt: Long = 0L,
    val inputLastPointerKind: String = "",
    val reason: String = "",
)

/** A session end is a non-droppable fence for every heartbeat of the same session. */
internal data class UiSessionEndRequest(
    val clientTimeMS: Long,
    val sessionID: String,
    val lastSequence: Long,
    val lifecycle: String = "detached",
    val tunnelStatus: String = "",
    val reason: String = "ended",
)

internal enum class UiTelemetryDisposition {
    Accepted,
    Coalesced,
    Persisted,
    Ended,
    AlreadyEnded,
    RejectedInvalid,
    RejectedStaleSequence,
    RejectedEnded,
    RejectedStaleSession,
    RejectedCapacity,
    RejectedClosed,
    Failed,
}

/**
 * Synchronous admission/persistence receipt returned to a future control.v1 provider.
 *
 * [sequence] is the lane's accepted high-water mark for the session. Only [persisted] proves that
 * the durable SharedPreferences sink has committed the corresponding fence or heartbeat.
 */
internal data class UiTelemetryReceipt(
    val sessionID: String,
    val sequence: Long,
    val disposition: UiTelemetryDisposition,
    val message: String = "",
) {
    val accepted: Boolean
        get() = disposition in ACCEPTED

    val persisted: Boolean
        get() = disposition in PERSISTED

    private companion object {
        val ACCEPTED = setOf(
            UiTelemetryDisposition.Accepted,
            UiTelemetryDisposition.Coalesced,
            UiTelemetryDisposition.Persisted,
            UiTelemetryDisposition.Ended,
            UiTelemetryDisposition.AlreadyEnded,
        )
        val PERSISTED = setOf(
            UiTelemetryDisposition.Persisted,
            UiTelemetryDisposition.Ended,
            UiTelemetryDisposition.AlreadyEnded,
        )
    }
}

/** Narrow typed boundary used by transport providers; it contains no JSON or Flutter callback. */
internal interface UiTelemetrySink {
    fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt

    fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt
}

/**
 * Bounded telemetry lane with an exact active-delegate owner.
 *
 * At most one not-yet-persisted heartbeat is retained for each admitted session. Replacing it is
 * explicit coalescing, not queue growth. A session end installs its in-memory fence before it is
 * queued, carries the latest pending heartbeat in front of that fence, and waits for the durable
 * sink receipt. Consequently a later heartbeat for that session cannot overtake or erase the end.
 */
internal class CoalescingUiTelemetrySink(
    private val delegate: UiTelemetrySink,
    private val maxPendingSessions: Int = DEFAULT_MAX_PENDING_SESSIONS,
    private val maxPendingEnds: Int = DEFAULT_MAX_PENDING_ENDS,
    private val endReceiptTimeoutMS: Long = DEFAULT_END_RECEIPT_TIMEOUT_MS,
    private val asyncOwner: AndroidActivityAsyncOwner = AndroidActivityAsyncOwner(
        ownerName = "netpilot-ui-telemetry",
        startTimeoutMs = DEFAULT_DELEGATE_START_TIMEOUT_MS,
        runningTimeoutMs = DEFAULT_DELEGATE_RUNNING_TIMEOUT_MS,
    ),
    telemetryGeneration: Long = nextTelemetryGeneration(),
) : UiTelemetrySink, AutoCloseable {
    private val lock = ReentrantLock()
    private val capacityChanged = lock.newCondition()
    private val pendingHeartbeats = LinkedHashMap<String, UiHeartbeatRequest>()
    private val highestAdmittedSequence = LinkedHashMap<String, Long>()
    private val endedSequences = LinkedHashMap<String, Long>()
    private val endCompletions = LinkedHashMap<String, CompletableFuture<UiTelemetryReceipt>>()
    private val pendingEnds = ArrayDeque<PendingEnd>()
    private val telemetryGeneration = telemetryGeneration.also {
        require(it > 0L) { "telemetry generation must be positive" }
    }
    private var nextDrainClaim = 0L
    private var activeDrainClaim: Long? = null
    private var activeDrainTicket: AndroidActivityAsyncTicket? = null
    private var activeWork: PendingWork? = null
    private var drainScheduled = false
    private var closed = false

    init {
        require(maxPendingSessions > 0) { "maxPendingSessions must be positive" }
        require(maxPendingEnds > 0) { "maxPendingEnds must be positive" }
        require(
            endReceiptTimeoutMS > 0L &&
                endReceiptTimeoutMS * 2L < CONTROL_V1_DEFAULT_DEADLINE_MS,
        ) {
            "bounded end admission plus receipt waits must remain below the control.v1 default deadline"
        }
    }

    override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt = lock.withLock {
        val sessionID = request.sessionID.trim()
        if (sessionID.isEmpty() || request.sequence <= 0L) {
            return rejected(request, UiTelemetryDisposition.RejectedInvalid, "session and positive sequence are required")
        }
        if (closed) {
            return rejected(request, UiTelemetryDisposition.RejectedClosed, "telemetry lane is closed")
        }
        endedSequences[sessionID]?.let { endedSequence ->
            return UiTelemetryReceipt(
                sessionID = sessionID,
                sequence = endedSequence,
                disposition = UiTelemetryDisposition.RejectedEnded,
                message = "session already ended",
            )
        }
        val highest = highestAdmittedSequence[sessionID] ?: 0L
        if (request.sequence <= highest) {
            return rejected(
                request,
                UiTelemetryDisposition.RejectedStaleSequence,
                "heartbeat sequence must increase strictly",
            )
        }
        val replacing = pendingHeartbeats.containsKey(sessionID)
        if (!replacing && pendingHeartbeats.size >= maxPendingSessions) {
            return rejected(request, UiTelemetryDisposition.RejectedCapacity, "telemetry session capacity is exhausted")
        }
        highestAdmittedSequence[sessionID] = request.sequence
        pendingHeartbeats[sessionID] = request.copy(sessionID = sessionID)
        trimSessionLedgerLocked()
        scheduleDrainLocked()
        if (closed) {
            return rejected(request, UiTelemetryDisposition.RejectedClosed, "telemetry executor rejected work")
        }
        UiTelemetryReceipt(
            sessionID = sessionID,
            sequence = request.sequence,
            disposition = if (replacing) UiTelemetryDisposition.Coalesced else UiTelemetryDisposition.Accepted,
        )
    }

    override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt {
        val sessionID = request.sessionID.trim()
        if (sessionID.isEmpty() || request.lastSequence < 0L) {
            return UiTelemetryReceipt(
                sessionID = sessionID,
                sequence = request.lastSequence,
                disposition = UiTelemetryDisposition.RejectedInvalid,
                message = "session and non-negative final sequence are required",
            )
        }

        lateinit var completion: CompletableFuture<UiTelemetryReceipt>
        var effectiveSequence = request.lastSequence
        lock.lock()
        try {
            val existing = endCompletions[sessionID]
            if (existing != null && !existing.isDone) {
                completion = existing
                effectiveSequence = endedSequences[sessionID] ?: request.lastSequence
            } else {
                if (existing != null) {
                    val previous = existing.getNow(null)
                    if (previous != null && previous.persisted) {
                        return UiTelemetryReceipt(
                            sessionID = sessionID,
                            sequence = previous.sequence,
                            disposition = UiTelemetryDisposition.AlreadyEnded,
                        )
                    }
                    // A failed/expired persistence attempt retains the in-memory fence but may be
                    // retried with the same session end until the durable sink confirms it.
                    endCompletions.remove(sessionID)
                }
                val highest = highestAdmittedSequence[sessionID] ?: 0L
                effectiveSequence = maxOf(request.lastSequence, highest, endedSequences[sessionID] ?: 0L)
                endedSequences[sessionID] = effectiveSequence
                highestAdmittedSequence[sessionID] = effectiveSequence
                completion = CompletableFuture()
                endCompletions[sessionID] = completion
                val admissionDeadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(endReceiptTimeoutMS)
                while (!closed && pendingEnds.size >= maxPendingEnds) {
                    val remaining = admissionDeadline - System.nanoTime()
                    if (remaining <= 0L) {
                        val failed = UiTelemetryReceipt(
                            sessionID = sessionID,
                            sequence = effectiveSequence,
                            disposition = UiTelemetryDisposition.Failed,
                            message = "session end admission timed out; in-memory fence remains active",
                        )
                        completion.complete(failed)
                        return failed
                    }
                    val interrupted = try {
                        capacityChanged.awaitNanos(remaining)
                        false
                    } catch (_: InterruptedException) {
                        true
                    }
                    if (interrupted) {
                        Thread.currentThread().interrupt()
                        val failed = UiTelemetryReceipt(
                            sessionID = sessionID,
                            sequence = effectiveSequence,
                            disposition = UiTelemetryDisposition.Failed,
                            message = "interrupted while admitting session end",
                        )
                        completion.complete(failed)
                        return failed
                    }
                }
                if (closed) {
                    val rejected = UiTelemetryReceipt(
                        sessionID = sessionID,
                        sequence = effectiveSequence,
                        disposition = UiTelemetryDisposition.RejectedClosed,
                        message = "telemetry lane is closed",
                    )
                    completion.complete(rejected)
                    return rejected
                }
                val pendingHeartbeat = pendingHeartbeats.remove(sessionID)
                pendingEnds.addLast(
                    PendingEnd(
                        heartbeat = pendingHeartbeat,
                        request = request.copy(sessionID = sessionID, lastSequence = effectiveSequence),
                        completion = completion,
                    ),
                )
                trimSessionLedgerLocked()
                scheduleDrainLocked()
            }
        } finally {
            lock.unlock()
        }

        return awaitEndReceipt(sessionID, effectiveSequence, completion)
    }

    private fun awaitEndReceipt(
        sessionID: String,
        sequence: Long,
        completion: CompletableFuture<UiTelemetryReceipt>,
    ): UiTelemetryReceipt =
        try {
            completion.get(endReceiptTimeoutMS, TimeUnit.MILLISECONDS)
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
            UiTelemetryReceipt(
                sessionID = sessionID,
                sequence = sequence,
                disposition = UiTelemetryDisposition.Failed,
                message = "interrupted while persisting session end",
            )
        } catch (_: TimeoutException) {
            UiTelemetryReceipt(
                sessionID = sessionID,
                sequence = sequence,
                disposition = UiTelemetryDisposition.Failed,
                message = "session end persistence timed out; in-memory fence remains active",
            )
        } catch (failure: Exception) {
            UiTelemetryReceipt(
                sessionID = sessionID,
                sequence = sequence,
                disposition = UiTelemetryDisposition.Failed,
                message = failure.cause?.message ?: failure.message.orEmpty(),
            )
        }

    override fun close() {
        val shouldClose = lock.withLock {
            if (closed) return@withLock false
            closed = true
            capacityChanged.signalAll()
            true
        }
        if (!shouldClose) return
        asyncOwner.close()
        failOutstandingEnds("telemetry lane closed before session end persistence completed")
    }

    private fun scheduleDrainLocked() {
        if (
            drainScheduled ||
            closed ||
            (pendingEnds.isEmpty() && pendingHeartbeats.isEmpty())
        ) {
            return
        }
        check(nextDrainClaim < Long.MAX_VALUE) { "telemetry drain claim ID exhausted" }
        nextDrainClaim += 1L
        val claim = nextDrainClaim
        drainScheduled = true
        activeDrainClaim = claim
        activeDrainTicket = null
        val admission = asyncOwner.admit(
            subjectGeneration = telemetryGeneration,
            name = "ui-telemetry-active-delegate",
            onTerminal = { terminal -> onDrainTerminal(claim, terminal) },
            action = { ticket -> runOne(claim, ticket) },
        )
        if (admission is AndroidActivityAsyncAdmission.Rejected) {
            settleRejectedDrainLocked(claim, admission.terminal)
        }
    }

    private fun runOne(claim: Long, ticket: AndroidActivityAsyncTicket) {
        val work = lock.withLock {
            if (closed || activeDrainClaim != claim) return
            activeDrainTicket = ticket
            val selected = when {
                pendingEnds.isNotEmpty() ->
                    pendingEnds.removeFirst().also { capacityChanged.signalAll() }
                pendingHeartbeats.isNotEmpty() -> {
                    val entry = pendingHeartbeats.entries.first()
                    pendingHeartbeats.remove(entry.key)
                    PendingHeartbeat(entry.value)
                }
                else -> null
            }
            activeWork = selected
            selected
        } ?: return
        val receipt = when (work) {
            is PendingHeartbeat -> try {
                delegate.submitHeartbeat(work.request)
            } catch (failure: Throwable) {
                UiTelemetryReceipt(
                    sessionID = work.request.sessionID,
                    sequence = work.request.sequence,
                    disposition = UiTelemetryDisposition.Failed,
                    message = failure.message ?: failure.javaClass.simpleName,
                )
            }
            is PendingEnd -> persistEnd(work)
        }
        lock.withLock {
            if (
                activeDrainClaim == claim &&
                activeDrainTicket == ticket &&
                activeWork === work
            ) {
                if (work is PendingEnd) work.completion.complete(receipt)
                activeWork = null
                capacityChanged.signalAll()
            }
        }
    }

    private fun persistEnd(work: PendingEnd): UiTelemetryReceipt =
        try {
            work.heartbeat?.let(delegate::submitHeartbeat)
            delegate.submitSessionEnd(work.request)
        } catch (failure: Throwable) {
            UiTelemetryReceipt(
                sessionID = work.request.sessionID,
                sequence = work.request.lastSequence,
                disposition = UiTelemetryDisposition.Failed,
                message = failure.message ?: failure.javaClass.simpleName,
            )
        }

    private fun onDrainTerminal(
        claim: Long,
        terminal: AndroidActivityAsyncTerminal,
    ) = lock.withLock {
        if (activeDrainClaim != claim) return@withLock
        val exactTicket = activeDrainTicket
        if (exactTicket != null && exactTicket != terminal.ticket) return@withLock
        val work = activeWork
        activeWork = null
        activeDrainClaim = null
        activeDrainTicket = null
        drainScheduled = false
        if (terminal.kind != AndroidActivityAsyncTerminalKind.Succeeded) {
            (work as? PendingEnd)?.completion?.complete(
                failedEnd(
                    work.request,
                    "telemetry active delegate terminated as ${terminal.kind}; " +
                        terminal.detail,
                ),
            )
            if (asyncOwner.snapshot().state != AndroidActivityAsyncOwnerState.Open) {
                closed = true
                pendingHeartbeats.clear()
                failOutstandingEndsLocked(
                    "telemetry active delegate owner is poisoned or closed",
                )
            }
        } else if (work is PendingEnd && !work.completion.isDone) {
            work.completion.complete(
                failedEnd(work.request, "telemetry delegate returned without an exact receipt"),
            )
        }
        capacityChanged.signalAll()
        scheduleDrainLocked()
    }

    private fun settleRejectedDrainLocked(
        claim: Long,
        terminal: AndroidActivityAsyncTerminal,
    ) {
        if (activeDrainClaim != claim) return
        activeDrainClaim = null
        activeDrainTicket = null
        activeWork = null
        drainScheduled = false
        closed = true
        pendingHeartbeats.clear()
        failOutstandingEndsLocked(
            "telemetry active delegate admission rejected as ${terminal.kind}",
        )
        capacityChanged.signalAll()
    }

    private fun failOutstandingEnds(message: String) = lock.withLock {
        failOutstandingEndsLocked(message)
    }

    private fun failOutstandingEndsLocked(message: String) {
        val active = activeWork as? PendingEnd
        active?.completion?.complete(failedEnd(active.request, message))
        while (pendingEnds.isNotEmpty()) {
            val pending = pendingEnds.removeFirst()
            pending.completion.complete(failedEnd(pending.request, message))
        }
        endCompletions.forEach { (sessionID, completion) ->
            completion.complete(
                UiTelemetryReceipt(
                    sessionID = sessionID,
                    sequence = endedSequences[sessionID] ?: 0L,
                    disposition = UiTelemetryDisposition.Failed,
                    message = message,
                ),
            )
        }
        capacityChanged.signalAll()
    }

    private fun failedEnd(request: UiSessionEndRequest, message: String): UiTelemetryReceipt =
        UiTelemetryReceipt(
            sessionID = request.sessionID,
            sequence = request.lastSequence,
            disposition = UiTelemetryDisposition.Failed,
            message = message,
        )

    private fun trimSessionLedgerLocked() {
        val maximum = maxPendingSessions + maxPendingEnds
        while (highestAdmittedSequence.size > maximum) {
            val candidate = highestAdmittedSequence.keys.firstOrNull { sessionID ->
                sessionID !in pendingHeartbeats &&
                    pendingEnds.none { it.request.sessionID == sessionID } &&
                    activeWorkSessionIDLocked() != sessionID &&
                    sessionID !in endedSequences
            } ?: break
            highestAdmittedSequence.remove(candidate)
        }
        while (endedSequences.size > maximum) {
            val candidate = endedSequences.keys.firstOrNull { sessionID ->
                pendingEnds.none { it.request.sessionID == sessionID } &&
                    activeWorkSessionIDLocked() != sessionID
            } ?: break
            endedSequences.remove(candidate)
            endCompletions.remove(candidate)
            highestAdmittedSequence.remove(candidate)
        }
    }

    private fun activeWorkSessionIDLocked(): String? = when (val work = activeWork) {
        is PendingHeartbeat -> work.request.sessionID
        is PendingEnd -> work.request.sessionID
        null -> null
    }

    /** Process-local owner evidence consumed by the typed OP218 projection. */
    internal fun snapshot(): AndroidActivityAsyncOwnerSnapshot = asyncOwner.snapshot()

    private fun rejected(
        request: UiHeartbeatRequest,
        disposition: UiTelemetryDisposition,
        message: String,
    ): UiTelemetryReceipt = UiTelemetryReceipt(
        sessionID = request.sessionID.trim(),
        sequence = request.sequence,
        disposition = disposition,
        message = message,
    )

    private sealed interface PendingWork

    private data class PendingHeartbeat(val request: UiHeartbeatRequest) : PendingWork

    private data class PendingEnd(
        val heartbeat: UiHeartbeatRequest?,
        val request: UiSessionEndRequest,
        val completion: CompletableFuture<UiTelemetryReceipt>,
    ) : PendingWork

    private companion object {
        val TELEMETRY_GENERATIONS = AtomicLong(0L)
        const val DEFAULT_MAX_PENDING_SESSIONS = 8
        const val DEFAULT_MAX_PENDING_ENDS = 8
        const val DEFAULT_END_RECEIPT_TIMEOUT_MS = 1_000L
        const val DEFAULT_DELEGATE_START_TIMEOUT_MS = 250L
        const val DEFAULT_DELEGATE_RUNNING_TIMEOUT_MS = 750L
        const val CONTROL_V1_DEFAULT_DEADLINE_MS = 5_000L

        fun nextTelemetryGeneration(): Long = TELEMETRY_GENERATIONS.updateAndGet { current ->
            check(current < Long.MAX_VALUE) { "telemetry generation exhausted" }
            current + 1L
        }
    }
}

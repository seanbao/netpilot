package app.netpilot.android

import java.util.concurrent.Executor
import java.util.concurrent.atomic.AtomicBoolean

internal fun interface AndroidPlatformAsyncOutboxFailureReporter {
    fun report(ticket: AndroidPlatformStatePostCommitWorkTicket, failure: Throwable)
}

/**
 * Non-blocking process boundary between post-commit scheduling and durable claim execution.
 *
 * Successful submission returns immediately. The delegate owns claim/external work on the injected
 * execution port, while an exactly-once drain guard guarantees that a crash before or after a
 * durable claim cannot leave the scheduler's in-memory duplicate token pinned forever. Admission
 * rejection is propagated synchronously so [AndroidPlatformOutboxScheduler] can clear the wake.
 */
internal class AndroidPlatformAsyncOutboxClaimWorker(
    private val execution: AndroidPlatformOutboxClaimExecutionPort,
    private val delegate: AndroidPlatformOutboxClaimWorker,
    private val failureReporter: AndroidPlatformAsyncOutboxFailureReporter =
        AndroidPlatformAsyncOutboxFailureReporter { _, _ -> },
) : AndroidPlatformOutboxClaimWorker {
    constructor(
        executor: Executor,
        delegate: AndroidPlatformOutboxClaimWorker,
        failureReporter: AndroidPlatformAsyncOutboxFailureReporter =
            AndroidPlatformAsyncOutboxFailureReporter { _, _ -> },
    ) : this(
        execution = AndroidPlatformExecutorBackedClaimExecutionPort(executor),
        delegate = delegate,
        failureReporter = failureReporter,
    )

    constructor(
        executionOwner: AndroidPlatformStateProcessOutboxExecutionOwner,
        delegate: AndroidPlatformOutboxClaimWorker,
        failureReporter: AndroidPlatformAsyncOutboxFailureReporter =
            AndroidPlatformAsyncOutboxFailureReporter { _, _ -> },
    ) : this(
        execution = executionOwner,
        delegate = delegate,
        failureReporter = failureReporter,
    )

    override fun wakeForDurableClaim(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        wakeDrained: () -> Unit,
    ) {
        val drained = AtomicBoolean(false)
        val drainOnce = {
            if (drained.compareAndSet(false, true)) wakeDrained()
        }
        execution.submitClaim(
            durableTicket = ticket,
            action = {
                try {
                    delegate.wakeForDurableClaim(ticket, drainOnce)
                } catch (failure: Throwable) {
                    // A missing/not-yet-attached handler is rejected before the pump reads or
                    // claims durable Authority. Preserve that exact distinction so a later
                    // Activity attachment may rescan the still-Ready row in this process. Every
                    // failure after wakeDrained remains outcome-unknown and is poisoned.
                    if (
                        !drained.get() &&
                        failure is AndroidPlatformOutboxPumpHandlerException
                    ) {
                        throw AndroidPlatformProcessOutboxBeforeEffectException(failure)
                    }
                    throw failure
                }
            },
            completion = { result ->
                result.exceptionOrNull()?.let { failure ->
                    try {
                        failureReporter.report(ticket, failure)
                    } catch (reportFailure: Throwable) {
                        if (reportFailure !== failure) failure.addSuppressed(reportFailure)
                    }
                }
                drainOnce()
            },
        )
    }
}

/** Compatibility seam for isolated JVM tests; production uses the process execution owner. */
private class AndroidPlatformExecutorBackedClaimExecutionPort(
    private val executor: Executor,
) : AndroidPlatformOutboxClaimExecutionPort {
    private val requestLock = Any()
    private var nextRequestID = 0L

    override fun submitClaim(
        durableTicket: AndroidPlatformStatePostCommitWorkTicket,
        action: () -> Unit,
        completion: (Result<Unit>) -> Unit,
    ): AndroidPlatformProcessOutboxExecutionTicket {
        val ticket = synchronized(requestLock) {
            check(nextRequestID < Long.MAX_VALUE) { "test claim execution request ID is exhausted" }
            nextRequestID += 1
            AndroidPlatformProcessOutboxExecutionTicket(
                ownerGeneration = 1,
                requestID = nextRequestID,
                work = AndroidPlatformProcessOutboxWorkIdentity(
                    lane = AndroidPlatformProcessOutboxExecutionLaneKind.DurableClaim,
                    durableClaim = durableTicket,
                ),
            )
        }
        executor.execute {
            val result = try {
                action()
                Result.success(Unit)
            } catch (failure: Throwable) {
                Result.failure(failure)
            }
            try {
                completion(result)
            } catch (completionFailure: Throwable) {
                result.exceptionOrNull()?.let { actionFailure ->
                    if (completionFailure !== actionFailure) {
                        actionFailure.addSuppressed(completionFailure)
                    }
                }
            }
        }
        return ticket
    }
}

package app.netpilot.android

import java.util.concurrent.locks.ReentrantLock
import kotlin.concurrent.withLock

/** Capability returned before a requester starts the durable-recovery foreground Service. */
internal class AndroidDurableRecoveryForegroundTakeoverRequest internal constructor(
    val generation: Long,
    private val coordinatorIdentity: Any,
) {
    init {
        require(generation > 0) { "foreground takeover request generation must be positive" }
    }

    internal fun belongsTo(identity: Any): Boolean = coordinatorIdentity === identity
}

/** Unforgeable fence for one recovery pass and the acknowledged requests it may cover. */
internal class AndroidDurableRecoveryForegroundPassToken internal constructor(
    val sequence: Long,
    val acknowledgedThroughGeneration: Long,
    private val coordinatorIdentity: Any,
) {
    init {
        require(sequence > 0) { "foreground recovery pass sequence must be positive" }
        require(acknowledgedThroughGeneration >= 0) {
            "foreground recovery pass coverage must be non-negative"
        }
    }

    internal fun belongsTo(identity: Any): Boolean = coordinatorIdentity === identity
}

/** Exact answer to one Service-side takeover coverage request. */
internal sealed interface AndroidDurableRecoveryForegroundTakeoverAcknowledgement {
    data class Covered(
        val acknowledgedThroughGeneration: Long,
    ) : AndroidDurableRecoveryForegroundTakeoverAcknowledgement

    data class Unknown(
        val requestGeneration: Long,
    ) : AndroidDurableRecoveryForegroundTakeoverAcknowledgement
}

/** Terminal result of one bounded wait for a registered takeover request. */
internal sealed interface AndroidDurableRecoveryForegroundTakeoverOutcome {
    val requestGeneration: Long

    data class Acknowledged(
        override val requestGeneration: Long,
        val acknowledgedThroughGeneration: Long,
    ) : AndroidDurableRecoveryForegroundTakeoverOutcome {
        init {
            require(acknowledgedThroughGeneration >= requestGeneration) {
                "foreground takeover acknowledgement does not cover its request"
            }
        }
    }

    data class TimedOut(
        override val requestGeneration: Long,
    ) : AndroidDurableRecoveryForegroundTakeoverOutcome

    data class Interrupted(
        override val requestGeneration: Long,
    ) : AndroidDurableRecoveryForegroundTakeoverOutcome
}

/** Terminal result of waiting for one acknowledged request to be covered by a recovery pass. */
internal sealed interface AndroidDurableRecoveryForegroundPassOutcome {
    val requestGeneration: Long

    data class Completed(
        override val requestGeneration: Long,
        val completedThroughGeneration: Long,
    ) : AndroidDurableRecoveryForegroundPassOutcome {
        init {
            require(completedThroughGeneration >= requestGeneration) {
                "foreground recovery pass completion does not cover its request"
            }
        }
    }

    data class FailedOutcomeUnknown(
        override val requestGeneration: Long,
        val failedThroughGeneration: Long,
    ) : AndroidDurableRecoveryForegroundPassOutcome {
        init {
            require(failedThroughGeneration >= requestGeneration) {
                "foreground recovery pass failure does not cover its request"
            }
        }
    }

    data class TimedOut(
        override val requestGeneration: Long,
    ) : AndroidDurableRecoveryForegroundPassOutcome

    data class Interrupted(
        override val requestGeneration: Long,
    ) : AndroidDurableRecoveryForegroundPassOutcome
}

/** Request-side seam used by the process singleton and the Worker-facing client. */
internal interface AndroidDurableRecoveryForegroundTakeoverRequester {
    fun registerRequest(): AndroidDurableRecoveryForegroundTakeoverRequest

    fun awaitAcknowledgement(
        request: AndroidDurableRecoveryForegroundTakeoverRequest,
        timeoutNanos: Long,
    ): AndroidDurableRecoveryForegroundTakeoverOutcome

    fun awaitRecoveryPass(
        request: AndroidDurableRecoveryForegroundTakeoverRequest,
        timeoutNanos: Long,
    ): AndroidDurableRecoveryForegroundPassOutcome
}

internal fun interface AndroidDurableRecoveryForegroundTakeoverLauncher {
    fun launch(request: AndroidDurableRecoveryForegroundTakeoverRequest)
}

/**
 * Process-local handoff between a durable-recovery requester and [NetpilotVpnService].
 *
 * A requester registers before launching the Service. Once framework foreground is established,
 * the exact Service generation owns the composition, and its first recovery step is accepted, one
 * acknowledgement advances a monotonic high-water mark only through the exact request generation
 * whose Service callback reached that proof. A later registered request therefore cannot be
 * released by an older callback. No Android API, executor, or caller thread is owned here, so the
 * same state machine is directly JVM-testable.
 */
internal class AndroidDurableRecoveryForegroundTakeoverCoordinator(
    private val monotonicNanos: () -> Long = System::nanoTime,
) : AndroidDurableRecoveryForegroundTakeoverRequester {
    private val identity = Any()
    private val lock = ReentrantLock()
    private val acknowledgementAdvanced = lock.newCondition()
    private val recoveryPassAdvanced = lock.newCondition()
    private var latestRegisteredGeneration = 0L
    private var acknowledgedThroughGeneration = 0L
    private var nextRecoveryPassSequence = 0L
    private var recoveryPassCompletedThroughGeneration = 0L
    private var recoveryPassFailedThroughGeneration = 0L
    private val openRecoveryPasses = mutableMapOf<Long, AndroidDurableRecoveryForegroundPassToken>()

    /** Allocates and registers the exact generation that a requester must later await. */
    override fun registerRequest(): AndroidDurableRecoveryForegroundTakeoverRequest = lock.withLock {
        check(latestRegisteredGeneration != Long.MAX_VALUE) {
            "foreground takeover request generation is exhausted"
        }
        latestRegisteredGeneration += 1
        AndroidDurableRecoveryForegroundTakeoverRequest(
            generation = latestRegisteredGeneration,
            coordinatorIdentity = identity,
        )
    }

    /**
     * Called only after foreground, Service-generation admission, composition acquisition, and
     * the first serialized recovery step have all succeeded.
     * Returns the monotonic coverage high-water, including when an earlier callback already covered
     * this request. Only a generation that was never registered is unknown.
     */
    fun acknowledgeRecoveryTakeoverEstablished(
        requestGeneration: Long,
    ): AndroidDurableRecoveryForegroundTakeoverAcknowledgement = lock.withLock {
        require(requestGeneration > 0) {
            "foreground takeover acknowledgement generation must be positive"
        }
        if (requestGeneration > latestRegisteredGeneration) {
            AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Unknown(requestGeneration)
        } else {
            if (requestGeneration > acknowledgedThroughGeneration) {
                acknowledgedThroughGeneration = requestGeneration
                acknowledgementAdvanced.signalAll()
            }
            AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(
                acknowledgedThroughGeneration,
            )
        }
    }

    /**
     * Waits no longer than [timeoutNanos]. An interrupt ends the wait, restores the interrupt flag,
     * and returns [AndroidDurableRecoveryForegroundTakeoverOutcome.Interrupted].
     */
    override fun awaitAcknowledgement(
        request: AndroidDurableRecoveryForegroundTakeoverRequest,
        timeoutNanos: Long,
    ): AndroidDurableRecoveryForegroundTakeoverOutcome {
        require(request.belongsTo(identity)) {
            "foreground takeover request belongs to another coordinator"
        }
        require(timeoutNanos > 0) { "foreground takeover acknowledgement timeout must be positive" }

        var restoreInterrupt = false
        val outcome = lock.withLock {
            if (acknowledgedThroughGeneration >= request.generation) {
                return@withLock acknowledged(request)
            }
            val startedAtNanos = monotonicNanos()
            var remainingNanos = timeoutNanos
            while (
                acknowledgedThroughGeneration < request.generation &&
                remainingNanos > 0
            ) {
                val conditionRemaining = try {
                    acknowledgementAdvanced.awaitNanos(remainingNanos)
                } catch (_: InterruptedException) {
                    restoreInterrupt = true
                    return@withLock if (
                        acknowledgedThroughGeneration >= request.generation
                    ) {
                        acknowledged(request)
                    } else {
                        AndroidDurableRecoveryForegroundTakeoverOutcome.Interrupted(
                            request.generation,
                        )
                    }
                }
                val elapsedNanos = (monotonicNanos() - startedAtNanos).coerceAtLeast(0)
                val clockRemaining = if (elapsedNanos >= timeoutNanos) {
                    0
                } else {
                    timeoutNanos - elapsedNanos
                }
                remainingNanos = minOf(conditionRemaining.coerceAtLeast(0), clockRemaining)
            }
            if (acknowledgedThroughGeneration >= request.generation) {
                acknowledged(request)
            } else {
                AndroidDurableRecoveryForegroundTakeoverOutcome.TimedOut(request.generation)
            }
        }
        if (restoreInterrupt) Thread.currentThread().interrupt()
        return outcome
    }

    /**
     * Freezes the takeover high-water before one authoritative recovery pass begins.
     * Requests acknowledged while the pass is running must be covered by a later pass.
     */
    fun beginRecoveryPass(): AndroidDurableRecoveryForegroundPassToken =
        beginRecoveryPass(allowUnrequestedFrameworkStart = false)

    /**
     * Android may redeliver a sticky Service start before any Worker/direct requester exists.
     *
     * That framework-owned pass must recover durable Authority without fabricating a takeover
     * acknowledgement. Its frozen coverage is zero unless a real requester was already
     * acknowledged; requests acknowledged while it runs remain owned by a later pass.
     */
    fun beginFrameworkRecoveryPass(): AndroidDurableRecoveryForegroundPassToken =
        beginRecoveryPass(allowUnrequestedFrameworkStart = true)

    private fun beginRecoveryPass(
        allowUnrequestedFrameworkStart: Boolean,
    ): AndroidDurableRecoveryForegroundPassToken = lock.withLock {
        check(allowUnrequestedFrameworkStart || acknowledgedThroughGeneration > 0) {
            "foreground recovery pass requires an established takeover"
        }
        check(nextRecoveryPassSequence != Long.MAX_VALUE) {
            "foreground recovery pass sequence is exhausted"
        }
        nextRecoveryPassSequence += 1
        AndroidDurableRecoveryForegroundPassToken(
            sequence = nextRecoveryPassSequence,
            acknowledgedThroughGeneration = acknowledgedThroughGeneration,
            coordinatorIdentity = identity,
        ).also { token -> openRecoveryPasses[token.sequence] = token }
    }

    fun completeRecoveryPass(token: AndroidDurableRecoveryForegroundPassToken): Boolean =
        finishRecoveryPass(token, succeeded = true)

    fun failRecoveryPassOutcomeUnknown(
        token: AndroidDurableRecoveryForegroundPassToken,
    ): Boolean = finishRecoveryPass(token, succeeded = false)

    /**
     * Publishes an outcome-unknown failure when an established Service cannot begin a fenced pass.
     * Only the caller's captured acknowledgement high-water is covered, and it must not exceed the
     * coordinator's current high-water. A later request therefore remains pending for its own exact
     * Service outcome even when an older Service is being torn down concurrently.
     */
    fun failEstablishedRecoveryOutcomeUnknown(
        acknowledgedThroughGeneration: Long,
    ): Boolean = lock.withLock {
        require(acknowledgedThroughGeneration > 0) {
            "foreground recovery failure coverage must be positive"
        }
        require(acknowledgedThroughGeneration <= this.acknowledgedThroughGeneration) {
            "foreground recovery failure cannot cover an unacknowledged request"
        }
        val failedThroughGeneration = acknowledgedThroughGeneration
        if (
            failedThroughGeneration <= maxOf(
                recoveryPassCompletedThroughGeneration,
                recoveryPassFailedThroughGeneration,
            )
        ) {
            return@withLock false
        }
        recoveryPassFailedThroughGeneration = failedThroughGeneration
        recoveryPassAdvanced.signalAll()
        true
    }

    /** Publishes completion only after [operation] returns normally; failures remain outcome-unknown. */
    fun <T> runRecoveryPass(operation: () -> T): T {
        val token = beginRecoveryPass()
        return runRecoveryPass(token, operation)
    }

    /** Runs one framework-redelivery pass while preserving zero requester coverage when needed. */
    fun <T> runFrameworkRecoveryPass(operation: () -> T): T {
        val token = beginFrameworkRecoveryPass()
        return runRecoveryPass(token, operation)
    }

    private fun <T> runRecoveryPass(
        token: AndroidDurableRecoveryForegroundPassToken,
        operation: () -> T,
    ): T {
        return try {
            val result = operation()
            check(completeRecoveryPass(token)) {
                "foreground recovery pass completion fence was stale"
            }
            result
        } catch (failure: Throwable) {
            failRecoveryPassOutcomeUnknown(token)
            throw failure
        }
    }

    /** Waits independently from takeover acknowledgement for this request's first covering pass. */
    override fun awaitRecoveryPass(
        request: AndroidDurableRecoveryForegroundTakeoverRequest,
        timeoutNanos: Long,
    ): AndroidDurableRecoveryForegroundPassOutcome {
        require(request.belongsTo(identity)) {
            "foreground recovery pass request belongs to another coordinator"
        }
        require(timeoutNanos > 0) { "foreground recovery pass timeout must be positive" }

        var restoreInterrupt = false
        val outcome = lock.withLock {
            recoveryPassOutcome(request)?.let { return@withLock it }
            val startedAtNanos = monotonicNanos()
            var remainingNanos = timeoutNanos
            while (remainingNanos > 0) {
                val conditionRemaining = try {
                    recoveryPassAdvanced.awaitNanos(remainingNanos)
                } catch (_: InterruptedException) {
                    restoreInterrupt = true
                    return@withLock recoveryPassOutcome(request)
                        ?: AndroidDurableRecoveryForegroundPassOutcome.Interrupted(
                            request.generation,
                        )
                }
                recoveryPassOutcome(request)?.let { return@withLock it }
                val elapsedNanos = (monotonicNanos() - startedAtNanos).coerceAtLeast(0)
                val clockRemaining = if (elapsedNanos >= timeoutNanos) {
                    0
                } else {
                    timeoutNanos - elapsedNanos
                }
                remainingNanos = minOf(conditionRemaining.coerceAtLeast(0), clockRemaining)
            }
            recoveryPassOutcome(request)
                ?: AndroidDurableRecoveryForegroundPassOutcome.TimedOut(request.generation)
        }
        if (restoreInterrupt) Thread.currentThread().interrupt()
        return outcome
    }

    private fun finishRecoveryPass(
        token: AndroidDurableRecoveryForegroundPassToken,
        succeeded: Boolean,
    ): Boolean = lock.withLock {
        if (!token.belongsTo(identity) || openRecoveryPasses.remove(token.sequence) !== token) {
            return@withLock false
        }
        if (succeeded) {
            recoveryPassCompletedThroughGeneration = maxOf(
                recoveryPassCompletedThroughGeneration,
                token.acknowledgedThroughGeneration,
            )
        } else {
            recoveryPassFailedThroughGeneration = maxOf(
                recoveryPassFailedThroughGeneration,
                token.acknowledgedThroughGeneration,
            )
        }
        recoveryPassAdvanced.signalAll()
        true
    }

    private fun recoveryPassOutcome(
        request: AndroidDurableRecoveryForegroundTakeoverRequest,
    ): AndroidDurableRecoveryForegroundPassOutcome? = when {
        recoveryPassCompletedThroughGeneration >= request.generation ->
            AndroidDurableRecoveryForegroundPassOutcome.Completed(
                requestGeneration = request.generation,
                completedThroughGeneration = recoveryPassCompletedThroughGeneration,
            )
        recoveryPassFailedThroughGeneration >= request.generation ->
            AndroidDurableRecoveryForegroundPassOutcome.FailedOutcomeUnknown(
                requestGeneration = request.generation,
                failedThroughGeneration = recoveryPassFailedThroughGeneration,
            )
        else -> null
    }

    private fun acknowledged(
        request: AndroidDurableRecoveryForegroundTakeoverRequest,
    ): AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged =
        AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged(
            requestGeneration = request.generation,
            acknowledgedThroughGeneration = acknowledgedThroughGeneration,
        )
}

/** Requester-side orchestration which makes register-before-launch an unskippable invariant. */
internal class AndroidDurableRecoveryForegroundTakeoverClient(
    private val launcher: AndroidDurableRecoveryForegroundTakeoverLauncher,
    private val timeoutNanos: Long,
    private val requester: AndroidDurableRecoveryForegroundTakeoverRequester =
        AndroidNetpilotDurableRecoveryForegroundTakeover,
) {
    init {
        require(timeoutNanos > 0) { "foreground takeover acknowledgement timeout must be positive" }
    }

    fun launchAndAwaitAcknowledgementSession(): AndroidDurableRecoveryForegroundTakeoverSession {
        val request = requester.registerRequest()
        launcher.launch(request)
        return AndroidDurableRecoveryForegroundTakeoverSession(
            request = request,
            outcome = requester.awaitAcknowledgement(request, timeoutNanos),
        )
    }

    fun launchAndAwaitAcknowledgement(): AndroidDurableRecoveryForegroundTakeoverOutcome =
        launchAndAwaitAcknowledgementSession().outcome

    fun awaitRecoveryPass(
        session: AndroidDurableRecoveryForegroundTakeoverSession,
        timeoutNanos: Long,
    ): AndroidDurableRecoveryForegroundPassOutcome {
        require(session.outcome is AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged) {
            "foreground recovery pass requires an acknowledged takeover session"
        }
        return requester.awaitRecoveryPass(session.request, timeoutNanos)
    }
}

internal data class AndroidDurableRecoveryForegroundTakeoverSession(
    val request: AndroidDurableRecoveryForegroundTakeoverRequest,
    val outcome: AndroidDurableRecoveryForegroundTakeoverOutcome,
)

/** Process singleton shared by recovery requesters and [NetpilotVpnService]. */
internal object AndroidNetpilotDurableRecoveryForegroundTakeover :
    AndroidDurableRecoveryForegroundTakeoverRequester {
    private val coordinator = AndroidDurableRecoveryForegroundTakeoverCoordinator()

    override fun registerRequest(): AndroidDurableRecoveryForegroundTakeoverRequest =
        coordinator.registerRequest()

    fun acknowledgeRecoveryTakeoverEstablished(
        requestGeneration: Long,
    ): AndroidDurableRecoveryForegroundTakeoverAcknowledgement =
        coordinator.acknowledgeRecoveryTakeoverEstablished(requestGeneration)

    fun <T> runRecoveryPass(operation: () -> T): T = coordinator.runRecoveryPass(operation)

    fun <T> runFrameworkRecoveryPass(operation: () -> T): T =
        coordinator.runFrameworkRecoveryPass(operation)

    fun failEstablishedRecoveryOutcomeUnknown(
        acknowledgedThroughGeneration: Long,
    ): Boolean = coordinator.failEstablishedRecoveryOutcomeUnknown(
        acknowledgedThroughGeneration,
    )

    override fun awaitAcknowledgement(
        request: AndroidDurableRecoveryForegroundTakeoverRequest,
        timeoutNanos: Long,
    ): AndroidDurableRecoveryForegroundTakeoverOutcome =
        coordinator.awaitAcknowledgement(request, timeoutNanos)

    override fun awaitRecoveryPass(
        request: AndroidDurableRecoveryForegroundTakeoverRequest,
        timeoutNanos: Long,
    ): AndroidDurableRecoveryForegroundPassOutcome =
        coordinator.awaitRecoveryPass(request, timeoutNanos)
}

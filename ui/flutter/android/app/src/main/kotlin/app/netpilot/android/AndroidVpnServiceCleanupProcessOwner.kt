package app.netpilot.android

import android.os.SystemClock
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference

internal data class AndroidVpnServiceCleanupProcessInstance(
    val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    val serviceInstanceID: AndroidVpnServiceProcessInstanceID,
)

internal interface AndroidVpnServiceCleanupProcessOwnerPort {
    val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch

    fun nextServiceInstance(): AndroidVpnServiceCleanupProcessInstance

    fun admitProvisional(
        serviceInstance: AndroidVpnServiceCleanupProcessInstance,
        foregroundGeneration: Long,
        startTimeoutMs: Long,
        totalTimeoutMs: Long,
        executeAttempt:
            (AndroidVpnServiceCleanupAttemptContext) -> AndroidVpnServiceCleanupAttemptResult,
        terminalObserver: (AndroidVpnServiceCleanupTerminal) -> Unit,
    ): AndroidVpnServiceCleanupAdmission

    fun admitDurable(
        key: AndroidVpnServiceCleanupKey.DurableRetirement,
        startTimeoutMs: Long,
        totalTimeoutMs: Long,
        executeAttempt:
            (AndroidVpnServiceCleanupAttemptContext) -> AndroidVpnServiceCleanupAttemptResult,
        terminalObserver: (AndroidVpnServiceCleanupTerminal) -> Unit,
    ): AndroidVpnServiceCleanupAdmission

    fun signal(
        ticket: AndroidVpnServiceCleanupTaskTicket,
        signal: AndroidVpnServiceCleanupSignal,
    ): Boolean

    fun snapshot(): AndroidVpnServiceCleanupAsyncSnapshot
}

/** Process-bound identity allocator and the only gateway to provisional cleanup admission. */
internal class AndroidVpnServiceCleanupProcessOwner(
    override val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    private val asyncOwner: AndroidVpnServiceCleanupAsyncOwner,
) : AndroidVpnServiceCleanupProcessOwnerPort {
    private val nextServiceInstanceID = AtomicLong()

    override fun nextServiceInstance(): AndroidVpnServiceCleanupProcessInstance {
        val instanceID = nextServiceInstanceID.updateAndGet { current ->
            check(current < Long.MAX_VALUE) { "VPN Service process instance ID exhausted" }
            current + 1
        }
        return AndroidVpnServiceCleanupProcessInstance(
            processEpoch = processEpoch,
            serviceInstanceID = AndroidVpnServiceProcessInstanceID(instanceID),
        )
    }

    override fun admitProvisional(
        serviceInstance: AndroidVpnServiceCleanupProcessInstance,
        foregroundGeneration: Long,
        startTimeoutMs: Long,
        totalTimeoutMs: Long,
        executeAttempt:
            (AndroidVpnServiceCleanupAttemptContext) -> AndroidVpnServiceCleanupAttemptResult,
        terminalObserver: (AndroidVpnServiceCleanupTerminal) -> Unit,
    ): AndroidVpnServiceCleanupAdmission {
        require(serviceInstance.processEpoch == processEpoch) {
            "provisional cleanup Service instance crossed its process owner"
        }
        return asyncOwner.admit(
            AndroidVpnServiceCleanupTaskSpec(
                key = AndroidVpnServiceCleanupKey.ProvisionalForeground(
                    processEpoch = processEpoch,
                    serviceInstanceID = serviceInstance.serviceInstanceID,
                    foregroundGeneration = foregroundGeneration,
                ),
                startTimeoutMs = startTimeoutMs,
                totalTimeoutMs = totalTimeoutMs,
                executeAttempt = executeAttempt,
                terminalObserver = terminalObserver,
            ),
        )
    }

    override fun admitDurable(
        key: AndroidVpnServiceCleanupKey.DurableRetirement,
        startTimeoutMs: Long,
        totalTimeoutMs: Long,
        executeAttempt:
            (AndroidVpnServiceCleanupAttemptContext) -> AndroidVpnServiceCleanupAttemptResult,
        terminalObserver: (AndroidVpnServiceCleanupTerminal) -> Unit,
    ): AndroidVpnServiceCleanupAdmission {
        require(key.processEpoch == processEpoch) {
            "durable cleanup key crossed its process owner"
        }
        return asyncOwner.admit(
            AndroidVpnServiceCleanupTaskSpec(
                key = key,
                startTimeoutMs = startTimeoutMs,
                totalTimeoutMs = totalTimeoutMs,
                executeAttempt = executeAttempt,
                terminalObserver = terminalObserver,
            ),
        )
    }

    override fun signal(
        ticket: AndroidVpnServiceCleanupTaskTicket,
        signal: AndroidVpnServiceCleanupSignal,
    ): Boolean = asyncOwner.signal(ticket, signal)

    override fun snapshot(): AndroidVpnServiceCleanupAsyncSnapshot = asyncOwner.snapshot()
}

/** The unique production process owner; neither Service replacement nor composition reset rotates it. */
internal object AndroidNetpilotVpnServiceCleanupProcessOwner :
    AndroidVpnServiceCleanupProcessOwnerPort {
    private val delegate by lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
        AndroidVpnServiceCleanupProcessOwner(
            processEpoch = AndroidNetpilotNativeRuntimeProcessIdentity.epoch(),
            asyncOwner = AndroidVpnServiceCleanupAsyncOwner(
                execution = AndroidVpnServiceCleanupBoundedExecutionPort(),
                deadlines = AndroidVpnServiceCleanupBoundedDeadlinePort(),
                elapsedMs = SystemClock::elapsedRealtime,
                capacity = PROCESS_CLEANUP_CAPACITY,
                reservedDurableCapacity = DURABLE_RETIREMENT_RESERVATION,
            ),
        )
    }

    override val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch
        get() = delegate.processEpoch

    override fun nextServiceInstance(): AndroidVpnServiceCleanupProcessInstance =
        delegate.nextServiceInstance()

    override fun admitProvisional(
        serviceInstance: AndroidVpnServiceCleanupProcessInstance,
        foregroundGeneration: Long,
        startTimeoutMs: Long,
        totalTimeoutMs: Long,
        executeAttempt:
            (AndroidVpnServiceCleanupAttemptContext) -> AndroidVpnServiceCleanupAttemptResult,
        terminalObserver: (AndroidVpnServiceCleanupTerminal) -> Unit,
    ): AndroidVpnServiceCleanupAdmission = delegate.admitProvisional(
        serviceInstance = serviceInstance,
        foregroundGeneration = foregroundGeneration,
        startTimeoutMs = startTimeoutMs,
        totalTimeoutMs = totalTimeoutMs,
        executeAttempt = executeAttempt,
        terminalObserver = terminalObserver,
    )

    override fun admitDurable(
        key: AndroidVpnServiceCleanupKey.DurableRetirement,
        startTimeoutMs: Long,
        totalTimeoutMs: Long,
        executeAttempt:
            (AndroidVpnServiceCleanupAttemptContext) -> AndroidVpnServiceCleanupAttemptResult,
        terminalObserver: (AndroidVpnServiceCleanupTerminal) -> Unit,
    ): AndroidVpnServiceCleanupAdmission = delegate.admitDurable(
        key = key,
        startTimeoutMs = startTimeoutMs,
        totalTimeoutMs = totalTimeoutMs,
        executeAttempt = executeAttempt,
        terminalObserver = terminalObserver,
    )

    override fun signal(
        ticket: AndroidVpnServiceCleanupTaskTicket,
        signal: AndroidVpnServiceCleanupSignal,
    ): Boolean = delegate.signal(ticket, signal)

    override fun snapshot(): AndroidVpnServiceCleanupAsyncSnapshot = delegate.snapshot()

    private const val PROCESS_CLEANUP_CAPACITY = 2
    private const val DURABLE_RETIREMENT_RESERVATION = 1
}

internal data class AndroidVpnServiceUnadmittedForegroundCleanupPolicy(
    val startTimeoutMs: Long,
    val totalTimeoutMs: Long,
    val retryDelayMs: Long,
    val maxExecutionAttempts: Int,
) {
    init {
        require(startTimeoutMs > 0) { "foreground cleanup start timeout must be positive" }
        require(totalTimeoutMs >= startTimeoutMs) {
            "foreground cleanup total timeout is shorter than its start timeout"
        }
        require(retryDelayMs >= 0) { "foreground cleanup retry delay must not be negative" }
        require(maxExecutionAttempts > 0) {
            "foreground cleanup execution attempt count must be positive"
        }
    }

    companion object {
        val Production = AndroidVpnServiceUnadmittedForegroundCleanupPolicy(
            startTimeoutMs = 1_000L,
            totalTimeoutMs = 10_000L,
            retryDelayMs = 100L,
            maxExecutionAttempts = 3,
        )
    }
}

/**
 * Admits one exact provisional generation and retains its claim until the owner's terminal callback.
 * A superseded generation autonomously hands the still-pending generation back through admission.
 */
internal class AndroidVpnServiceUnadmittedForegroundCleanupScheduler(
    private val cleanupOwner: AndroidVpnServiceCleanupProcessOwnerPort,
    private val serviceInstance: AndroidVpnServiceCleanupProcessInstance,
    private val logicalCleanup: AndroidVpnServiceDurableLogicalCleanupTracker,
    private val stopForeground: () -> Boolean,
    private val terminalObserver: (String, AndroidVpnServiceCleanupTerminal) -> Unit,
    private val policy: AndroidVpnServiceUnadmittedForegroundCleanupPolicy =
        AndroidVpnServiceUnadmittedForegroundCleanupPolicy.Production,
) {
    init {
        require(serviceInstance.processEpoch == cleanupOwner.processEpoch) {
            "unadmitted cleanup Service instance crossed its process owner"
        }
    }

    fun schedule(reason: String): AndroidVpnServiceCleanupAdmission? {
        require(reason.isNotBlank()) { "unadmitted foreground cleanup reason is required" }
        val generation = logicalCleanup.pendingForegroundGeneration() ?: return null
        val claim = AtomicReference<AndroidVpnServiceForegroundCleanupClaim?>()
        val executionFailures = AtomicInteger()
        return cleanupOwner.admitProvisional(
            serviceInstance = serviceInstance,
            foregroundGeneration = generation,
            startTimeoutMs = policy.startTimeoutMs,
            totalTimeoutMs = policy.totalTimeoutMs,
            executeAttempt = {
                executeAttempt(
                    expectedGeneration = generation,
                    retainedClaim = claim,
                    executionFailures = executionFailures,
                )
            },
            terminalObserver = { terminal ->
                claim.getAndSet(null)?.release()
                try {
                    terminalObserver(reason, terminal)
                } finally {
                    val pending = logicalCleanup.pendingForegroundGeneration()
                    if (pending != null && pending != generation) {
                        // The old key is terminal and no longer consumes capacity. A concurrent
                        // caller may win admission; exact-key coalescing makes either ordering safe.
                        schedule("superseded unadmitted foreground generation=$generation")
                    }
                }
            },
        )
    }

    private fun executeAttempt(
        expectedGeneration: Long,
        retainedClaim: AtomicReference<AndroidVpnServiceForegroundCleanupClaim?>,
        executionFailures: AtomicInteger,
    ): AndroidVpnServiceCleanupAttemptResult {
        val exactClaim = retainedClaim.get() ?: when (
            val admission = logicalCleanup.claimForegroundCleanup(expectedGeneration)
        ) {
            is AndroidVpnServiceForegroundCleanupClaimAdmission.Claimed -> {
                if (retainedClaim.compareAndSet(null, admission.claim)) {
                    admission.claim
                } else {
                    admission.claim.release()
                    checkNotNull(retainedClaim.get())
                }
            }
            AndroidVpnServiceForegroundCleanupClaimAdmission.AlreadyCompleted ->
                return AndroidVpnServiceCleanupAttemptResult.Completed
            AndroidVpnServiceForegroundCleanupClaimAdmission.Superseded ->
                return AndroidVpnServiceCleanupAttemptResult.Completed
            AndroidVpnServiceForegroundCleanupClaimAdmission.ClaimedByAnotherAttempt ->
                return AndroidVpnServiceCleanupAttemptResult.RetryAfter(
                    delayMs = policy.retryDelayMs,
                    detail = "exact foreground cleanup generation is already claimed",
                )
        }

        return when (val attempt = exactClaim.attempt(stopForeground)) {
            AndroidVpnServiceExactForegroundCleanupAttempt.Completed,
            AndroidVpnServiceExactForegroundCleanupAttempt.AlreadyCompleted,
            AndroidVpnServiceExactForegroundCleanupAttempt.Superseded,
            -> AndroidVpnServiceCleanupAttemptResult.Completed
            AndroidVpnServiceExactForegroundCleanupAttempt.ClaimReleased ->
                AndroidVpnServiceCleanupAttemptResult.RetryAfter(
                    delayMs = policy.retryDelayMs,
                    detail = "exact foreground cleanup claim was released",
                )
            is AndroidVpnServiceExactForegroundCleanupAttempt.Failed -> {
                val failureCount = executionFailures.updateAndGet { current ->
                    check(current < Int.MAX_VALUE) {
                        "foreground cleanup execution failure count exhausted"
                    }
                    current + 1
                }
                if (failureCount < policy.maxExecutionAttempts) {
                    AndroidVpnServiceCleanupAttemptResult.RetryAfter(
                        delayMs = policy.retryDelayMs,
                        detail = "framework foreground stop remains retryable",
                    )
                } else {
                    AndroidVpnServiceCleanupAttemptResult.FailedPermanent(
                        detail = "framework foreground stop exhausted its bounded attempts",
                        failure = attempt.failure,
                    )
                }
            }
        }
    }
}

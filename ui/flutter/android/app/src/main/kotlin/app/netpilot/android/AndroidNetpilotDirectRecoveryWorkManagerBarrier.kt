package app.netpilot.android

import android.content.Context
import android.os.SystemClock
import androidx.work.WorkManager

/**
 * Android production owner for the process-local direct-recovery priority window.
 *
 * A JobScheduler-created cold process activates this owner before it starts the recovery Service.
 * Until native Authority converges, WorkManager operations are retained behind the pure barrier so
 * opening the process graph cannot resurrect an unfinished WorkSpec ahead of the direct wake. The
 * direct A/B watchdog remains armed throughout the window, so this changes scheduler priority, not
 * durable execution authority.
 */
internal object AndroidNetpilotDirectRecoveryWorkManagerBarrier :
    AndroidPlatformDirectRecoveryWorkManagerDeferral {
    const val TIMEOUT_MS =
        AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_LEASE_DURATION_MS +
            AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_STANDBY_GRACE_MS

    @Volatile
    private var releaseOwner = newReleaseOwner()

    @Volatile
    private var workManagerFallbackOwner:
        AndroidPlatformDirectRecoveryWorkManagerFallbackSingleFlight? = null

    @Volatile
    private var current = newCoordinator()

    /** One cold A/B callback owns Service launch; its near-simultaneous peer only joins the fence. */
    fun activateForColdLaunch(context: Context): AndroidPlatformDirectRecoveryColdLaunchAdmission? {
        if (!releaseOwner.canActivateDirectGeneration()) {
            NetpilotLog.e(
                TAG,
                "direct recovery release owner is unavailable; cold activation remains closed",
            )
            return null
        }
        return current.activateForColdLaunch(
            context = context.applicationContext,
            nowMonotonicMs = SystemClock.elapsedRealtime(),
        )
    }

    override fun isActive(): Boolean = current.isActive()

    override fun runOrDefer(
        prepareForDeferral: () -> Unit,
        immediate: (preparedForDeferral: Boolean) -> Unit,
        deferred: () -> Unit,
        coalescingKey: AndroidPlatformDirectRecoveryWorkManagerDeferralKey?,
        onCapacityOverflow: () -> Unit,
    ): Boolean = current.runOrDefer(
        prepareForDeferral = prepareForDeferral,
        immediate = immediate,
        deferred = deferred,
        coalescingKey = coalescingKey,
        onCapacityOverflow = onCapacityOverflow,
    )

    /** A terminal Authority observation opens WorkManager; wake failures cannot undo the commit. */
    fun resolveTerminalSafely(): Boolean = current.resolveTerminalSafely()

    /** Monotonic lease-bound expiry prevents a failed direct path from suppressing fallback work. */
    fun expireSafely(): Boolean = current.expireSafely(SystemClock.elapsedRealtime())

    /** Runs monotonic expiry on the release owner; its fallback observer arms WorkManager. */
    fun expireAsync(
        reason: String,
        onAcceptedFailure: ((AndroidPlatformDirectRecoveryReleaseTerminal) -> Unit)? = null,
    ): Boolean = dispatchAsync(
        name = "expiry:$reason",
        onAcceptedFailure = { terminal ->
            reportAcceptedReleaseFailure(terminal)
            onAcceptedFailure?.invoke(terminal)
        },
    ) { expireSafely() }

    /**
     * Process-lifetime bounded dispatch used when JobService's main Handler rejects work.
     *
     * Returning `true` means the exact action was accepted. Every failure after that point is
     * delivered once through [onAcceptedFailure], including accepted-never-run and outcome-unknown
     * running timeout terminals.
     */
    fun dispatchAsync(
        name: String,
        onAcceptedFailure: (AndroidPlatformDirectRecoveryReleaseTerminal) -> Unit,
        action: () -> Unit,
    ): Boolean {
        require(name.isNotBlank()) { "direct recovery async action name must not be blank" }
        return releaseOwner.dispatch(name, onAcceptedFailure, action)
    }

    private fun reportAcceptedReleaseFailure(
        terminal: AndroidPlatformDirectRecoveryReleaseTerminal,
    ) {
        NetpilotLog.e(
            TAG,
            "accepted direct recovery release reached ${terminal.kind.name}: ${terminal.name}",
            terminal.cause,
        )
    }

    internal fun resetForTests() {
        releaseOwner.closeForTests()
        releaseOwner = newReleaseOwner()
        workManagerFallbackOwner = null
        current = newCoordinator()
    }

    internal fun releaseOwnerSnapshotForTests():
        AndroidPlatformDirectRecoveryReleaseOwnerSnapshot = releaseOwner.snapshot()

    private fun fallbackOwner(
        applicationContext: Context,
    ): AndroidPlatformDirectRecoveryWorkManagerFallbackSingleFlight {
        workManagerFallbackOwner?.let { return it }
        return synchronized(this) {
            workManagerFallbackOwner ?: AndroidPlatformDirectRecoveryWorkManagerFallbackSingleFlight(
                dispatcher = AndroidPlatformDirectRecoveryReleaseAsyncOwner(
                    capacity = 2,
                    reportFailure = { terminal ->
                        NetpilotLog.e(
                            TAG,
                            "direct recovery WorkManager fallback owner " +
                                "${terminal.kind.name}: ${terminal.name}",
                            terminal.cause,
                        )
                    },
                ),
                arm = {
                    AndroidWorkManagerDurableRecoveryWakeScheduler
                        .directRecoveryFallback(applicationContext)
                        .armAllNativeEffects()
                },
                reportFailure = { reason, failure ->
                    NetpilotLog.w(
                        TAG,
                        "direct recovery WorkManager fallback arm failed after $reason",
                        failure,
                    )
                },
            ).also { workManagerFallbackOwner = it }
        }
    }

    private fun newCoordinator() =
        AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(
            barrier = AndroidPlatformDirectRecoveryWorkManagerBarrier(TIMEOUT_MS),
            sessionPrefix = SESSION_PREFIX,
            canActivate = { _ ->
                AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull() == null &&
                    !WorkManager.isInitialized()
            },
            initializeWorkManager = { applicationContext: Context ->
                // Keep Releasing fenced until initialization permanently disqualifies a new cold
                // direct barrier. Enqueue/await remains on the single-flight background owner.
                WorkManager.getInstance(applicationContext)
            },
            requestWorkManagerRearm = { generation, applicationContext, reason ->
                fallbackOwner(applicationContext).request(generation, reason)
            },
            reportFailure = { reason, failure ->
                // Native terminal/Host proof is already durable. Adapter faults may restore a
                // wake backend, but never reinterpret the committed native effect as failed.
                NetpilotLog.w(
                    TAG,
                    "direct recovery WorkManager barrier $reason failed",
                    failure,
                )
            },
        )

    private fun newReleaseOwner() = AndroidPlatformDirectRecoveryReleaseAsyncOwner(
        reportFailure = { terminal ->
            val message = "direct recovery release ${terminal.kind.name}: ${terminal.name}; " +
                terminal.detail
            if (terminal.cause == null) {
                NetpilotLog.e(TAG, message)
            } else {
                NetpilotLog.e(TAG, message, terminal.cause)
            }
        },
    )

    private const val SESSION_PREFIX = "netpilot-direct-recovery-process"
    private const val TAG = "DirectRecoveryBarrier"
}

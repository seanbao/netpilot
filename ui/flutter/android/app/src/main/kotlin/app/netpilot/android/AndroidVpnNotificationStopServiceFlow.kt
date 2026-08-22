package app.netpilot.android

/** Synchronous Receiver handoff result; no BroadcastReceiver lifetime crosses this boundary. */
internal sealed interface AndroidVpnNotificationStopForegroundHandoff {
    data object RejectedMalformedTarget : AndroidVpnNotificationStopForegroundHandoff

    data object Launched : AndroidVpnNotificationStopForegroundHandoff

    data class Failed(
        val failure: Throwable,
    ) : AndroidVpnNotificationStopForegroundHandoff
}

/**
 * Freezes the decoded target before diagnostics and foreground-Service launch.
 *
 * Diagnostics are observer-only. Their failure cannot suppress the exact Service handoff, while a
 * launcher failure is returned synchronously to the Receiver for bounded logging.
 */
internal fun handOffAndroidVpnNotificationStopToForegroundService(
    target: AndroidVpnNotificationStopTarget?,
    reportIngress: (AndroidVpnNotificationStopTarget) -> Unit,
    launch: (AndroidVpnNotificationStopTarget) -> Unit,
): AndroidVpnNotificationStopForegroundHandoff {
    val exactTarget = target
        ?: return AndroidVpnNotificationStopForegroundHandoff.RejectedMalformedTarget
    runCatching { reportIngress(exactTarget) }
    return try {
        launch(exactTarget)
        AndroidVpnNotificationStopForegroundHandoff.Launched
    } catch (failure: Throwable) {
        AndroidVpnNotificationStopForegroundHandoff.Failed(failure)
    }
}

/** Re-arming a consumed one-shot action never grants a different tunnel Stop authority. */
internal sealed interface AndroidVpnNotificationStopRearmResult {
    data object Rearmed : AndroidVpnNotificationStopRearmResult
    data object NoLongerCurrent : AndroidVpnNotificationStopRearmResult
    data class Failed(val failure: Throwable) : AndroidVpnNotificationStopRearmResult
}

/** Runs inside the existing notification publication lock and Service owner fence. */
internal fun rearmFailedAndroidVpnNotificationStop(
    expectedTarget: AndroidVpnNotificationStopTarget,
    currentTarget: () -> AndroidVpnNotificationStopTarget?,
    notificationTarget: () -> AndroidVpnNotificationStopTarget?,
    publishSameTarget: () -> Unit,
): AndroidVpnNotificationStopRearmResult = try {
    if (
        currentTarget() != expectedTarget ||
        notificationTarget() != expectedTarget ||
        currentTarget() != expectedTarget
    ) {
        AndroidVpnNotificationStopRearmResult.NoLongerCurrent
    } else {
        publishSameTarget()
        AndroidVpnNotificationStopRearmResult.Rearmed
    }
} catch (failure: Throwable) {
    AndroidVpnNotificationStopRearmResult.Failed(failure)
}

/** Exact Service-generation request; the locator itself still grants no mutation authority. */
internal data class AndroidVpnNotificationStopServiceRequest(
    val target: AndroidVpnNotificationStopTarget,
    val serviceStartID: Int,
    val serviceOwnerGeneration: Long,
) {
    init {
        require(serviceStartID > 0) { "notification Stop Service start ID must be positive" }
        require(serviceOwnerGeneration > 0) {
            "notification Stop Service owner generation must be positive"
        }
    }

    companion object {
        const val TIMEOUT_MS = 8_000L
    }
}

internal data class AndroidVpnNotificationStopServiceExecution<CompositionT : Any>(
    val composition: CompositionT?,
    val result: AndroidVpnNotificationStopResult,
)

/**
 * Purely injectable actor flow: acquire current process composition, re-read Authority through the
 * coordinator, and report exactly one Service-generation outcome.
 */
internal class AndroidVpnNotificationStopServiceActorFlow<CompositionT : Any>(
    private val acquireComposition: () -> CompositionT,
    private val stageStop: (
        CompositionT,
        AndroidVpnNotificationStopTarget,
        AndroidVpnNotificationStopExecutionPermit,
    ) -> AndroidVpnNotificationStopResult,
    private val elapsedMs: () -> Long,
    private val reportOutcome: (
        AndroidVpnNotificationStopServiceRequest,
        AndroidVpnNotificationStopResult,
        Long,
    ) -> Unit,
) {
    fun execute(
        request: AndroidVpnNotificationStopServiceRequest,
    ): AndroidVpnNotificationStopServiceExecution<CompositionT> {
        var composition: CompositionT? = null
        val result = try {
            // Cold composition rebuild is FGS-owned and intentionally outside the former
            // BroadcastReceiver budget. The fixed CAS budget starts only once Authority is ready.
            composition = acquireComposition()
            val stageStartedElapsedMs = elapsedMs()
            check(stageStartedElapsedMs >= 0) {
                "notification Stop Service staging clock is invalid"
            }
            val deadlineElapsedMs = if (
                stageStartedElapsedMs > Long.MAX_VALUE -
                    AndroidVpnNotificationStopServiceRequest.TIMEOUT_MS
            ) {
                Long.MAX_VALUE
            } else {
                stageStartedElapsedMs + AndroidVpnNotificationStopServiceRequest.TIMEOUT_MS
            }
            val permit = AndroidVpnNotificationStopExecutionPermit {
                runCatching { elapsedMs() }
                    .getOrNull()
                    ?.let { now -> now >= 0 && now < deadlineElapsedMs }
                    ?: false
            }
            stageStop(checkNotNull(composition), request.target, permit)
        } catch (failure: Throwable) {
            AndroidVpnNotificationStopResult.Failed(
                detail = "notification Stop Service execution failed",
                failure = failure,
            )
        }
        val recordedElapsedMs = runCatching { elapsedMs() }
            .getOrDefault(0L)
        runCatching { reportOutcome(request, result, recordedElapsedMs) }
        return AndroidVpnNotificationStopServiceExecution(composition, result)
    }
}

/** The transient FGS may stop only when no durable work and no pre-existing owner depend on it. */
internal enum class AndroidVpnNotificationStopServiceDisposition {
    RetainForDurableExecution,
    RetireCommittedOwner,
    PreserveExistingDurableOwner,
    StopTransientOwner,
}

internal fun notificationStopServiceDisposition(
    result: AndroidVpnNotificationStopResult,
    existingDurableOwner: Boolean,
): AndroidVpnNotificationStopServiceDisposition = when (result) {
    is AndroidVpnNotificationStopResult.Staged,
    is AndroidVpnNotificationStopResult.DurableWakeDeferred,
    -> AndroidVpnNotificationStopServiceDisposition.RetainForDurableExecution
    is AndroidVpnNotificationStopResult.Committed ->
        AndroidVpnNotificationStopServiceDisposition.RetireCommittedOwner
    AndroidVpnNotificationStopResult.NoActiveTunnel,
    AndroidVpnNotificationStopResult.Superseded,
    AndroidVpnNotificationStopResult.Cancelled,
    is AndroidVpnNotificationStopResult.Failed,
    -> if (existingDurableOwner) {
        AndroidVpnNotificationStopServiceDisposition.PreserveExistingDurableOwner
    } else {
        AndroidVpnNotificationStopServiceDisposition.StopTransientOwner
    }
}

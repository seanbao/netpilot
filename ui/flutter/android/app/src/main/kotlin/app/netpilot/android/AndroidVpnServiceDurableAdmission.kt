package app.netpilot.android

import java.util.concurrent.atomic.AtomicBoolean

/**
 * Accepts only an already validated start and keeps durable admission/Authority behind the FGS ack.
 */
internal inline fun <Result> withAndroidVpnFrameworkForegroundAcknowledged(
    validatedStart: AndroidPlatformNativeServiceValidatedStartEnvelope,
    acknowledge: () -> AndroidVpnFrameworkForegroundAcknowledgement,
    onAcknowledgementFailure: (
        AndroidVpnFrameworkForegroundAcknowledgement.Rejected,
    ) -> Result,
    afterAcknowledgement: (AndroidPlatformNativeServiceValidatedStartEnvelope) -> Result,
): Result = when (val acknowledgement = acknowledge()) {
    AndroidVpnFrameworkForegroundAcknowledgement.Acknowledged ->
        afterAcknowledgement(validatedStart)
    is AndroidVpnFrameworkForegroundAcknowledgement.Rejected ->
        onAcknowledgementFailure(acknowledgement)
}

internal sealed interface AndroidVpnFrameworkForegroundAcknowledgement {
    data object Acknowledged : AndroidVpnFrameworkForegroundAcknowledgement

    data class Rejected(
        val preservedDurableOwner: Boolean,
    ) : AndroidVpnFrameworkForegroundAcknowledgement
}

internal enum class AndroidVpnServiceStartReturnMode {
    NotSticky,
    Sticky,
}

/**
 * A process-local, narrow seam around the already-selected Android Service restart contract.
 *
 * Production installs nothing, so [AndroidVpnServiceStartReturnModeInterception.select] is an
 * identity operation. Debug process-death probes may install one interceptor without teaching the
 * production policy about diagnostics scenarios. Interceptor failures always fall back to the
 * exact production selection.
 */
internal fun interface AndroidVpnServiceStartReturnModeInterceptor {
    fun intercept(
        productionMode: AndroidVpnServiceStartReturnMode,
    ): AndroidVpnServiceStartReturnMode
}

internal object AndroidVpnServiceStartReturnModeInterception {
    private val identity = AndroidVpnServiceStartReturnModeInterceptor { productionMode ->
        productionMode
    }

    @Volatile
    private var interceptor: AndroidVpnServiceStartReturnModeInterceptor = identity

    fun select(
        productionMode: AndroidVpnServiceStartReturnMode,
    ): AndroidVpnServiceStartReturnMode {
        val selectedInterceptor = interceptor
        return try {
            selectedInterceptor.intercept(productionMode)
        } catch (_: Throwable) {
            productionMode
        }
    }

    /**
     * Installs [replacement] and returns the exact previous interceptor so a scoped caller can
     * restore it with a later [install] call.
     */
    @Synchronized
    fun install(
        replacement: AndroidVpnServiceStartReturnModeInterceptor,
    ): AndroidVpnServiceStartReturnModeInterceptor {
        val previous = interceptor
        interceptor = replacement
        return previous
    }
}

internal sealed interface AndroidVpnServiceStartReturnEvidence {
    data class RejectedBeforeValidation(
        val preservedDurableOwner: Boolean,
    ) : AndroidVpnServiceStartReturnEvidence

    data class ForegroundAcknowledgementFailed(
        val preservedDurableOwner: Boolean,
    ) : AndroidVpnServiceStartReturnEvidence

    data class ForegroundAcknowledged(
        val validatedStart: AndroidPlatformNativeServiceValidatedStartEnvelope,
    ) : AndroidVpnServiceStartReturnEvidence
}

/**
 * Selects Android's restart contract without retaining an Intent or an executable command.
 *
 * Only [AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledged] may carry a start, and its
 * sealed envelope has already crossed either the complete wire-decoding boundary or the
 * framework-owned null START_STICKY boundary. A rejected callback may keep sticky ownership only
 * when it demonstrably preserved an earlier durable foreground owner.
 */
internal fun androidVpnServiceStartReturnMode(
    evidence: AndroidVpnServiceStartReturnEvidence,
): AndroidVpnServiceStartReturnMode = when (evidence) {
    is AndroidVpnServiceStartReturnEvidence.RejectedBeforeValidation ->
        evidence.preservedDurableOwner.toStartReturnMode()
    is AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledgementFailed ->
        evidence.preservedDurableOwner.toStartReturnMode()
    is AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledged ->
        AndroidVpnServiceStartReturnMode.Sticky
}

private fun Boolean.toStartReturnMode(): AndroidVpnServiceStartReturnMode =
    if (this) AndroidVpnServiceStartReturnMode.Sticky else AndroidVpnServiceStartReturnMode.NotSticky

internal enum class AndroidVpnServiceDurableStartSource {
    DurableDispatch,
    DurableRecovery,
    NotificationStop,
}

/** Exact actor admission; notification leases remain transient until explicitly promoted. */
internal class AndroidVpnServiceDurableAdmissionLease internal constructor(
    val startID: Int,
    val source: AndroidVpnServiceDurableStartSource,
    val preExistingDurableOwner: Boolean,
) {
    init {
        require(startID > 0) { "durable Service admission start ID must be positive" }
    }
}

/**
 * Linearizable first-command fence for one durable-only Service instance.
 *
 * The unadmitted state matters when Android destroys a Service after [onCreate] but before a valid
 * command is accepted: that instance has no logical Authority to retire. Cleanup admission and a
 * retained durable owner are deliberately separate facts: a notification-only foreground handoff
 * needs provisional cleanup but does not own durable runtime unless its Authority result is staged.
 */
internal class AndroidVpnServiceDurableAdmissionGate {
    // Selection is sticky for teardown, even if the owner was released.
    @Volatile
    private var selected = false

    private enum class Owner { Idle, Active, Closed }

    @Volatile
    private var owner = Owner.Idle

    private val closed: Boolean
        get() = owner == Owner.Closed

    private val notificationLeases =
        linkedMapOf<Int, AndroidVpnServiceDurableAdmissionLease>()

    val admitted: Boolean
        get() = selected

    /**
     * Read-only, single-load snapshot for notification presentation. A framework
     * start holds admission before the foreground effect and publication locks.
     * A publisher already inside those locks must never reacquire admission.
     * All mutations and guarded actions below still serialize on this gate.
     */
    val ownerActive: Boolean
        get() = owner == Owner.Active

    @Synchronized
    fun admitServiceStart(
        isCurrentService: Boolean,
        startID: Int,
        source: AndroidVpnServiceDurableStartSource,
    ): AndroidVpnServiceDurableAdmissionLease? {
        require(startID > 0) { "durable Service admission start ID must be positive" }
        if (closed || !isCurrentService) return null
        val lease = AndroidVpnServiceDurableAdmissionLease(
            startID = startID,
            source = source,
            preExistingDurableOwner = ownerActive,
        )
        selected = true
        if (source == AndroidVpnServiceDurableStartSource.NotificationStop) {
            check(notificationLeases.putIfAbsent(startID, lease) == null) {
                "notification Service start was admitted twice"
            }
        } else {
            owner = Owner.Active
        }
        return lease
    }

    /** Promotes only the exact still-open notification admission that created durable work. */
    @Synchronized
    fun promoteNotification(
        lease: AndroidVpnServiceDurableAdmissionLease,
    ): Boolean {
        if (closed || !removeExactNotificationLease(lease)) return false
        owner = Owner.Active
        return true
    }

    /** Completes one terminal notification without changing any pre-existing durable owner. */
    @Synchronized
    fun completeNotification(
        lease: AndroidVpnServiceDurableAdmissionLease,
    ): Boolean = removeExactNotificationLease(lease)

    /**
     * Runs one exact notification transition while owner mutation is excluded. The callback must
     * remain non-blocking and may re-enter this gate to complete or promote the same lease.
     */
    @Synchronized
    fun <Result : Any> withExactNotificationLease(
        lease: AndroidVpnServiceDurableAdmissionLease,
        action: (ownerActive: Boolean) -> Result,
    ): Result? {
        val current = notificationLeases[lease.startID] ?: return null
        if (current !== lease || closed) return null
        return action(ownerActive)
    }

    /**
     * Claims an optional admitted lease and settles its provisional start under the owner lock.
     * A null lease is meaningful: an accepted actor may have failed before its action first ran.
     */
    @Synchronized
    fun <Result : Any> withNotificationFailureState(
        startID: Int,
        action: (
            admission: AndroidVpnServiceDurableAdmissionLease?,
            ownerActive: Boolean,
        ) -> Result,
    ): Result = action(
        notificationLeases.remove(startID),
        ownerActive,
    )

    /** Serializes a provisional start decision with every retained-owner transition. */
    @Synchronized
    fun <Result : Any> withOwnerState(
        action: (ownerActive: Boolean) -> Result,
    ): Result = action(ownerActive)

    /** Publishes owner-free before start-ID finalization so a pending notification can take over. */
    @Synchronized
    fun releaseDurableOwner(): Boolean {
        if (!ownerActive) return false
        owner = Owner.Idle
        return true
    }

    /** Runs a non-blocking ownership action while close is excluded by the same admission lock. */
    @Synchronized
    fun <Result : Any> withOwnerActive(action: () -> Result): Result? {
        if (!ownerActive) return null
        return action()
    }

    /** Excludes close while one validated callback publishes and generations its foreground. */
    @Synchronized
    fun <Result : Any> withOpen(action: () -> Result): Result? {
        if (closed) return null
        return action()
    }

    /**
     * Permanently rejects later queued starts and atomically reports whether admission won first.
     */
    @Synchronized
    fun close(): Boolean {
        owner = Owner.Closed
        notificationLeases.clear()
        return selected
    }

    private fun removeExactNotificationLease(
        lease: AndroidVpnServiceDurableAdmissionLease,
    ): Boolean {
        if (lease.source != AndroidVpnServiceDurableStartSource.NotificationStop) return false
        val current = notificationLeases[lease.startID] ?: return false
        if (current !== lease) return false
        notificationLeases.remove(lease.startID)
        return true
    }
}

/**
 * Exact one-callback permit proving that revoke ingress and the native lane were fenced before
 * durable Stop staging began.
 *
 * This deliberately is not a retirement receipt. The current Service capability, native ledger,
 * and durable owner evidence remain attached until Stop staging has either returned or failed, so
 * moving the fail-closed fence ahead of SQLite cannot erase the owner that the Stop must clean up.
 */
internal class AndroidVpnServiceRevokeFencePermit internal constructor(
    val durableControl: Boolean,
    val reason: String,
) {
    init {
        require(reason.isNotBlank() && reason == reason.trim()) {
            "Android VPN revoke fence reason is invalid"
        }
    }
}

/** Result of one framework revoke callback after its synchronous fail-closed boundary. */
internal class AndroidVpnServiceRevokeExecution internal constructor(
    val fence: AndroidVpnServiceRevokeFencePermit,
    val durableStop: Result<AndroidVpnNotificationStopResult>,
) {
    fun finish(
        recordStop: (AndroidVpnNotificationStopResult) -> Unit,
        reportFailure: (Throwable) -> Unit,
        retire: () -> Unit,
        stopService: () -> Unit,
    ) {
        try {
            durableStop.mapCatching(recordStop).onFailure(reportFailure)
        } finally {
            try {
                retire()
            } finally {
                stopService()
            }
        }
    }
}

/**
 * One-way proof that Android revoked this exact VpnService instance's platform ownership.
 *
 * The proof is scoped to one framework Service object. A replacement instance starts with a fresh
 * fence, so a later permission grant cannot inherit the previous instance's revoked authority.
 */
internal class AndroidVpnServicePlatformOwnershipFence {
    private val revoked = AtomicBoolean()

    fun revoke(): Boolean = revoked.compareAndSet(false, true)

    fun isRevoked(): Boolean = revoked.get()

    // The native ledger remains available for cleanup after Android has withdrawn the VPN.
    fun confirmsCurrentOwner(readNativeOwner: () -> Boolean): Boolean =
        !isRevoked() && readNativeOwner() && !isRevoked()
}

/**
 * Orders the synchronous revoke boundary ahead of the potentially blocking SQLite/Outbox path.
 *
 * [durableControl] must be the direct result of closing this Service instance's admission gate.
 * The lifecycle publication and process-wide native lanes are fenced unconditionally because VPN
 * permission is application-wide and Android may deliver the callback to an already-retired Service
 * instance. Recovery callbacks and notification replay are then invalidated before the durable Stop
 * is staged. Full ledger retirement is intentionally left to the caller after [stageDurableStop]
 * returns.
 */
internal fun executeAndroidVpnServiceRevoke(
    durableControl: Boolean,
    reason: String,
    publishPlatformOwnershipRevoked: () -> Unit,
    fenceIngress: (String) -> Unit,
    fenceNativeLane: (String) -> Unit,
    invalidateRecovery: () -> Unit,
    retireNotificationReplay: () -> Unit,
    stageDurableStop: () -> AndroidVpnNotificationStopResult,
): AndroidVpnServiceRevokeExecution {
    val canonicalReason = reason.trim()
    require(canonicalReason.isNotEmpty()) { "Android VPN revoke reason is empty" }
    publishPlatformOwnershipRevoked()
    fenceIngress(canonicalReason)
    fenceNativeLane(canonicalReason)
    invalidateRecovery()
    retireNotificationReplay()
    val fence = AndroidVpnServiceRevokeFencePermit(durableControl, canonicalReason)
    return AndroidVpnServiceRevokeExecution(
        fence = fence,
        durableStop = runCatching(stageDurableStop),
    )
}
